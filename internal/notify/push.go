package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	KindWebhook = "webhook"
	KindNtfy    = "ntfy"
	KindGotify  = "gotify"

	maxText = 3500 // ntfy macht aus mehr als 4096 Byte einen Anhang
)

var (
	Kinds = []string{KindWebhook, KindNtfy, KindGotify}
	Langs = []string{"de", "en"}
	topic = regexp.MustCompile(`^/[-_A-Za-z0-9]{1,64}$`)

	// quiet: Wer einen Eintrag so kennzeichnet, rechnet damit, dass er nicht antwortet.
	quiet = []string{"maintenance", "planned", "retired"}
)

// Push meldet, ob das Ziel ein Mensch mit Handy ist und kein Programm.
func (w Webhook) Push() bool { return w.Kind == KindNtfy || w.Kind == KindGotify }

// Wants sagt, ob dieses Ziel von dem Ereignis erfahren soll. status ist der des betroffenen Eintrags.
func (w Webhook) Wants(event, status string) bool {
	if len(w.Events) > 0 && !slices.Contains(w.Events, event) {
		return false
	}
	return !w.Push() || !strings.HasPrefix(event, "check.") || !slices.Contains(quiet, status)
}

func validURL(kind, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > 2000 {
		return false
	}
	if kind == KindWebhook {
		return true
	}
	return u.RawQuery == "" && u.Fragment == "" && (kind != KindNtfy || topic.MatchString(strings.TrimSuffix(u.Path, "/")))
}

func sameHost(a, b string) bool {
	x, errA := url.Parse(a)
	y, errB := url.Parse(b)
	return errA == nil && errB == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

type phrase struct{ de, en string }

func (p phrase) in(lang string) string {
	if lang == "en" {
		return p.en
	}
	return p.de
}

var phrases = map[string]phrase{
	"entry.create": {"Eintrag angelegt", "Entry created"}, "entry.update": {"Eintrag geändert", "Entry changed"},
	"entry.status": {"Status geändert", "Status changed"}, "entry.rename": {"Eintrag umbenannt", "Entry renamed"},
	"entry.restore": {"Frühere Fassung wiederhergestellt", "Earlier version restored"}, "entry.move": {"Eintrag verschoben", "Entry moved"},
	"entry.delete": {"Eintrag gelöscht", "Entry deleted"}, "entry.undelete": {"Eintrag wiederhergestellt", "Entry restored"},
	"folder.create": {"Ordner angelegt", "Folder created"}, "folder.rename": {"Ordner umbenannt", "Folder renamed"},
	"folder.move": {"Ordner verschoben", "Folder moved"}, "folder.delete": {"Ordner gelöscht", "Folder deleted"},
	"folder.undelete": {"Ordner wiederhergestellt", "Folder restored"}, "comment.create": {"Neuer Kommentar", "New comment"},
	"check.down": {"Nicht erreichbar", "Unreachable"}, "check.up": {"Wieder erreichbar", "Reachable again"},
	"check.certificate": {"Zertifikat läuft ab", "Certificate is expiring"},
	DiscoveryNew:        {"Neue Geräte gefunden", "New devices found"}, SourceFailed: {"Quelle nicht lesbar", "Source not readable"},
	BackupFailed: {"Backup gescheitert", "Backup failed"}, pingEvent: {"Testmeldung von Racklore", "Test message from Racklore"},
}

var (
	several = phrase{"%d Meldungen", "%d messages"}
	since   = phrase{"%s, %s Uhr (UTC)", "%s, %s (UTC)"}
	hints   = map[string]phrase{
		"space":  {"Zu wenig freier Speicherplatz.", "Not enough free disk space."},
		"target": {"Der Zielordner ist nicht erreichbar oder nicht beschreibbar.", "The target folder is unavailable or not writable."},
		"verify": {"Die geschriebene Datei war beschädigt.", "The written file was damaged."},
	}
	seeLog = phrase{"Einzelheiten stehen im Log.", "See the log for details."}
)

type text struct {
	title, body, link string
	urgent            bool
}

// describe macht aus Meldungen einen Text. Zieladressen der Prüfungen stehen nie darin.
func (s *Service) describe(lang string, list []*Delivery) (t text, err error) {
	lines := make([]string, len(list))
	for i, d := range list {
		var p Payload
		if err := json.Unmarshal([]byte(d.Payload), &p); err != nil {
			return t, fmt.Errorf("meldung lesen: %w", err)
		}
		t.urgent = t.urgent || p.Event == "check.down" || p.Event == BackupFailed
		what, link := phrases[p.Event].in(lang), s.base
		if p.Node != nil {
			what = p.Node.Title + ": " + what
			if link != "" && p.Event != "entry.delete" && p.Event != "folder.delete" {
				link += map[bool]string{true: "/f/", false: "/e/"}[p.Node.Kind == "folder"] + p.Node.ID
			}
		}
		if p.Reason != "" && (p.Event == DiscoveryNew || p.Event == SourceFailed) {
			what += ": " + p.Reason
		}
		if link != "" && p.Event == DiscoveryNew {
			link += "/found"
		}
		detail := fmt.Sprintf(since.in(lang), p.At.UTC().Format("2006-01-02"), p.At.UTC().Format("15:04"))
		if p.Event == BackupFailed {
			hint, ok := hints[p.Reason]
			if !ok {
				hint = seeLog
			}
			detail = hint.in(lang) + "\n" + detail
		}
		t.title, t.body, t.link = what, detail, link
		lines[i] = what
	}
	if len(list) > 1 {
		t.title, t.body, t.link = "Racklore: "+fmt.Sprintf(several.in(lang), len(list)), strings.Join(lines, "\n"), s.base
	}
	t.title, t.body = shorten(t.title, 250), shorten(t.body, maxText)
	return t, nil
}

func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit] + " …"
}

func (s *Service) pushRequest(ctx context.Context, w Webhook, list []*Delivery, token string) (*http.Request, error) {
	t, err := s.describe(w.Lang, list)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(w.URL)
	if err != nil {
		return nil, err
	}
	var body map[string]any
	header := http.Header{}
	if w.Kind == KindNtfy {
		// JSON geht an die Serveradresse, das Thema steht im Inhalt.
		body = map[string]any{"topic": strings.Trim(u.Path, "/"), "title": t.title, "message": t.body, "priority": 3}
		if t.urgent {
			body["priority"] = 4
		}
		if t.link != "" {
			body["click"] = t.link
		}
		u.Path = "/"
		if token != "" {
			header.Set("Authorization", "Bearer "+token)
		}
	} else {
		body = map[string]any{"title": t.title, "message": t.body, "priority": 5}
		if t.urgent {
			body["priority"] = 8
		}
		if t.link != "" {
			body["extras"] = map[string]any{"client::notification": map[string]any{"click": map[string]any{"url": t.link}}}
		}
		u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), "/message") + "/message"
		header.Set("X-Gotify-Key", token)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header = header
	return req, nil
}
