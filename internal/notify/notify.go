// Package notify meldet Änderungen an Webhooks, ntfy und Gotify. Welche Ereignisse es gibt, steht in Events.
package notify

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/outbound"
	"racklore/internal/problem"
	"racklore/internal/secret"
)

// Events sind die Vorgänge aus dem Audit-Log, die Beobachter und Webhooks erreichen.
var Events = []string{
	"entry.create", "entry.update", "entry.status", "entry.rename", "entry.restore", "entry.move", "entry.delete", "entry.undelete",
	"folder.create", "folder.rename", "folder.move", "folder.delete", "folder.undelete", "comment.create",
	"check.down", "check.up", "check.certificate", BackupFailed, DiscoveryNew, SourceFailed,
}

// Diese Ereignisse betreffen keinen einzelnen Eintrag.
const (
	BackupFailed = "backup.failed"
	DiscoveryNew = "discovery.new"
	SourceFailed = "source.failed"
)

const (
	pingEvent = "ping"
	timeout   = 10 * time.Second
	batch     = 20
	parallel  = 4
	keepFor   = 30 * 24 * time.Hour
	maxHooks  = 50
	pushFor   = 30 * time.Minute // so lange lohnt sich eine Handy-Meldung
)

// backoff bestimmt die Pausen zwischen den Versuchen. Danach gilt die Zustellung als gescheitert.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour}

type Webhook struct {
	ID        string
	Kind      string
	Lang      string // Sprache der Texte, bei Webhooks ohne Bedeutung
	Name      string
	URL       string
	Events    []string // leer: alle
	Active    bool
	Secret    []byte // verschlüsselt; bei ntfy und Gotify das Zugangstoken
	CreatedAt time.Time
}

type Delivery struct {
	ID        string
	WebhookID string
	Event     string
	Payload   string
	State     string // pending, delivered, failed
	Attempts  int
	NextAt    time.Time
	Status    int
	Error     string
	CreatedAt time.Time
}

// Payload ist der Inhalt einer Meldung. Texte und Felder fehlen bewusst; Empfänger holen sie über die API.
type Payload struct {
	ID    string    `json:"id"`
	Event string    `json:"event"`
	At    time.Time `json:"at"`
	Actor string    `json:"actor"`
	Node  *Node     `json:"node,omitempty"`
	// Reason nennt bei gescheiterten Sicherungen die Ursache, bei neuen Funden ihre Zahl und sonst den Namen der Quelle.
	Reason string `json:"reason,omitempty"`
}

type Node struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	TypeID string `json:"typeId,omitempty"`
	Status string `json:"status,omitempty"`
}

type Store interface {
	Webhooks(ctx context.Context) ([]Webhook, error)
	SaveWebhook(ctx context.Context, w Webhook) error
	DeleteWebhook(ctx context.Context, id string) error
	Deliveries(ctx context.Context, webhookID string, limit int) ([]Delivery, error)
	InsertDelivery(ctx context.Context, d Delivery) error
	DueDeliveries(ctx context.Context, now time.Time, limit int) ([]Delivery, error)
	UpdateDelivery(ctx context.Context, d Delivery) error
	DeleteDeliveriesBefore(ctx context.Context, before time.Time) error
	AuditAuth(ctx context.Context, userID, action, subject string, detail map[string]any) error
}

type Service struct {
	store  Store
	box    *secret.Box
	client *http.Client
	base   string // öffentliche Adresse für Verweise, kann leer sein
	log    *slog.Logger
	now    func() time.Time
}

func NewService(s Store, box *secret.Box, guard *outbound.Guard, baseURL string, log *slog.Logger) *Service {
	return &Service{store: s, box: box, client: guard.Client(timeout), base: baseURL, log: log, now: time.Now}
}

func (s *Service) List(ctx context.Context, v access.Viewer) ([]Webhook, error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	return s.store.Webhooks(ctx)
}

// Save legt an oder ändert. Das Geheimnis zum Prüfen der Signatur kommt nur beim Anlegen eines Webhooks zurück.
// token gilt für ntfy und Gotify: nil lässt das bisherige stehen.
func (s *Service) Save(ctx context.Context, v access.Viewer, w Webhook, token *string) (_ Webhook, plain string, err error) {
	if !v.IsAdmin() {
		return w, "", problem.ErrForbidden
	}
	all, err := s.store.Webhooks(ctx)
	if err != nil {
		return w, "", err
	}
	var old Webhook
	if w.ID != "" {
		i := slices.IndexFunc(all, func(x Webhook) bool { return x.ID == w.ID })
		if i < 0 {
			return w, "", problem.ErrNotFound
		}
		old = all[i]
		w.Kind = old.Kind // die Art legt fest, was das Geheimnis bedeutet
		w.Lang = cmp.Or(w.Lang, old.Lang)
	}
	w.Kind, w.Lang = cmp.Or(w.Kind, KindWebhook), cmp.Or(w.Lang, "de")

	var bad problem.Validation
	w.Name, w.URL = strings.Join(strings.Fields(w.Name), " "), strings.TrimSpace(w.URL)
	if w.Name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(w.Name) > 100 {
		bad.Add("name", "too_long")
	}
	if !validURL(w.Kind, w.URL) {
		bad.Add("url", "invalid_url")
	}
	if !slices.Contains(Kinds, w.Kind) {
		bad.Add("kind", "invalid_option")
	}
	if !slices.Contains(Langs, w.Lang) {
		bad.Add("lang", "invalid_option")
	}
	for _, e := range w.Events {
		if !slices.Contains(Events, e) {
			bad.Add("events", "invalid_option")
			break
		}
	}
	if w.Push() {
		switch {
		case token != nil:
			value := strings.TrimSpace(*token)
			if len(value) > 500 || strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' || r > '~' }) {
				bad.Add("token", "invalid_option")
			} else if value == "" && w.Kind == KindGotify {
				bad.Add("token", "required")
			}
			token = &value
		case w.ID == "" && w.Kind == KindGotify, len(old.Secret) > 0 && !sameHost(old.URL, w.URL):
			bad.Add("token", "required") // ein gespeichertes Token geht nie an einen anderen Server
		}
	}
	if err := bad.Err(); err != nil {
		return w, "", err
	}
	action := "webhook.update"
	if w.ID == "" {
		if len(all) >= maxHooks {
			return w, "", problem.Invalid("name", "too_many")
		}
		action, w.ID, w.CreatedAt, w.Secret = "webhook.create", uuid.NewV7().String(), s.now(), []byte{}
		if !w.Push() {
			plain = rand.Text() + rand.Text()
			w.Secret = s.seal(w.ID, plain)
		}
	} else {
		w.Secret, w.CreatedAt = old.Secret, old.CreatedAt
	}
	if w.Push() && token != nil {
		if w.Secret = []byte{}; *token != "" {
			w.Secret = s.seal(w.ID, *token)
		}
	}
	if err := s.store.SaveWebhook(ctx, w); err != nil {
		return w, "", err
	}
	// Die Adresse bleibt draußen, sie enthält bei manchen Diensten ein Zugangstoken.
	return w, plain, s.store.AuditAuth(ctx, v.UserID(), action, w.ID, map[string]any{"name": w.Name, "kind": w.Kind, "active": w.Active})
}

func (s *Service) seal(id, plain string) []byte { return s.box.Seal("webhook:"+id, []byte(plain)) }

// Announce meldet etwas, das keinen Eintrag betrifft.
func (s *Service) Announce(ctx context.Context, event, reason string) error {
	hooks, err := s.store.Webhooks(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	body, err := json.Marshal(Payload{ID: uuid.NewV7().String(), Event: event, At: now.UTC(), Reason: reason})
	if err != nil {
		return err
	}
	for _, w := range hooks {
		if !w.Active || !w.Wants(event, "") {
			continue
		}
		if err := s.store.InsertDelivery(ctx, Delivery{ID: uuid.NewV7().String(), WebhookID: w.ID, Event: event, Payload: string(body),
			State: "pending", NextAt: now, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	if err := s.store.DeleteWebhook(ctx, id); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, v.UserID(), "webhook.delete", id, nil)
}

func (s *Service) Deliveries(ctx context.Context, v access.Viewer, id string) ([]Delivery, error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	return s.store.Deliveries(ctx, id, 50)
}

// Ping stellt sofort zu und meldet das Ergebnis, ohne es zu wiederholen.
func (s *Service) Ping(ctx context.Context, v access.Viewer, id string) (Delivery, error) {
	hooks, err := s.List(ctx, v)
	if err != nil {
		return Delivery{}, err
	}
	i := slices.IndexFunc(hooks, func(w Webhook) bool { return w.ID == id })
	if i < 0 {
		return Delivery{}, problem.ErrNotFound
	}
	d := Delivery{ID: uuid.NewV7().String(), WebhookID: id, Event: pingEvent, State: "failed", CreatedAt: s.now(), NextAt: s.now()}
	body, err := json.Marshal(Payload{ID: d.ID, Event: d.Event, At: d.CreatedAt})
	if err != nil {
		return d, err
	}
	d.Payload = string(body)
	if err := s.store.InsertDelivery(ctx, d); err != nil {
		return d, err
	}
	s.send(ctx, hooks[i], &d)
	return d, s.store.UpdateDelivery(ctx, d)
}

// Run stellt fällige Meldungen zu, bis ctx endet.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := s.deliverDue(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("webhooks zustellen", "fehler", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) deliverDue(ctx context.Context) error {
	due, err := s.store.DueDeliveries(ctx, s.now(), batch)
	if err != nil || len(due) == 0 {
		return err
	}
	hooks, err := s.store.Webhooks(ctx)
	if err != nil {
		return err
	}
	jobs := group(hooks, due)
	slots, results := make(chan struct{}, parallel), make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if j.hook.Active {
				s.send(ctx, j.hook, j.list...)
			} else {
				for _, d := range j.list {
					d.State, d.Error = "failed", "inactive"
				}
			}
			if ctx.Err() != nil { // beim Beenden abgebrochene Versuche zählen nicht
				return
			}
			for _, d := range j.list {
				results[i] = errors.Join(results[i], s.store.UpdateDelivery(ctx, *d))
			}
		})
	}
	wg.Wait()
	return errors.Join(results...)
}

type job struct {
	hook Webhook
	list []*Delivery
}

// group fasst gleichzeitig fällige Handy-Meldungen je Ziel zusammen. Webhooks bekommen jede einzeln.
func group(hooks []Webhook, due []Delivery) (jobs []job) {
	pushed := map[string]int{}
	for i := range due {
		d := &due[i]
		h := slices.IndexFunc(hooks, func(w Webhook) bool { return w.ID == d.WebhookID })
		if h < 0 {
			continue // inzwischen gelöscht, die Meldung ist mit verschwunden
		}
		if at, ok := pushed[d.WebhookID]; ok {
			jobs[at].list = append(jobs[at].list, d)
			continue
		}
		if hooks[h].Push() {
			pushed[d.WebhookID] = len(jobs)
		}
		jobs = append(jobs, job{hooks[h], []*Delivery{d}})
	}
	return jobs
}

// Sign berechnet die Signatur, die Empfänger nachrechnen. Der Zeitstempel erlaubt ihnen, alte Meldungen abzuweisen.
func Sign(key, timestamp, body string) string {
	mac := hmac.New(sha256.New, []byte(key))
	io.WriteString(mac, timestamp+"."+body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// send stellt eine Meldung zu, bei ntfy und Gotify auch mehrere als eine Nachricht.
func (s *Service) send(ctx context.Context, w Webhook, list ...*Delivery) {
	if w.Push() {
		// Eine Meldung von gestern erschreckt nur, der Zustand kann längst ein anderer sein.
		list = slices.DeleteFunc(slices.Clone(list), func(d *Delivery) bool {
			old := s.now().Sub(d.CreatedAt) > pushFor
			if old {
				d.State, d.Error = "failed", cmp.Or(d.Error, "expired")
			}
			return old
		})
		if len(list) == 0 {
			return
		}
	}
	status, err := s.post(ctx, w, list)
	reason := ""
	if err != nil {
		reason = outbound.Reason(err)
	} else if status < 200 || status >= 300 {
		reason = "http_status"
	}
	for _, d := range list {
		d.Attempts++
		d.Status, d.Error = status, reason
		switch {
		case reason == "":
			d.State = "delivered"
		case d.Event == pingEvent || d.Attempts > len(backoff):
			d.State = "failed"
		default:
			d.NextAt = s.now().Add(backoff[d.Attempts-1])
			if w.Push() && d.NextAt.Sub(d.CreatedAt) > pushFor {
				d.State = "failed"
			}
		}
	}
}

func (s *Service) post(ctx context.Context, w Webhook, list []*Delivery) (status int, err error) {
	var key []byte
	if len(w.Secret) > 0 {
		if key, err = s.box.Open("webhook:"+w.ID, w.Secret); err != nil {
			return 0, err
		}
	}
	req, err := s.request(ctx, w, list, string(key))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Racklore")
	res, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	// Der Inhalt interessiert nicht. Ein wenig lesen, damit die Verbindung wiederverwendbar bleibt.
	if _, err := io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)); err != nil {
		return res.StatusCode, fmt.Errorf("antwort lesen: %w", err)
	}
	return res.StatusCode, nil
}

func (s *Service) request(ctx context.Context, w Webhook, list []*Delivery, key string) (*http.Request, error) {
	if w.Push() {
		return s.pushRequest(ctx, w, list, key)
	}
	d := list[0]
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, strings.NewReader(d.Payload))
	if err != nil {
		return nil, err
	}
	at := strconv.FormatInt(s.now().Unix(), 10)
	req.Header.Set("X-Racklore-Event", d.Event)
	req.Header.Set("X-Racklore-Delivery", d.ID)
	req.Header.Set("X-Racklore-Timestamp", at)
	req.Header.Set("X-Racklore-Signature", Sign(key, at, d.Payload))
	return req, nil
}

func (s *Service) Clean(ctx context.Context) error {
	return s.store.DeleteDeliveriesBefore(ctx, s.now().Add(-keepFor))
}
