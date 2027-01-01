// Package discovery liest Proxmox, UniFi, Docker, OPNsense und FRITZ!Box, schlägt Gefundenes als Einträge vor und hält übernommene aktuell.
//
// Gelesen wird nur. Einträge und Beziehungen entstehen ausschließlich über die Pakete node und relation, damit Rechte,
// Verlauf und Audit-Log gelten. Namen aus fremden Systemen sind fremde Eingaben: Sie werden gekürzt, als Text
// ausgegeben und stehen nie in Fehlermeldungen.
package discovery

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/outbound"
	"racklore/internal/relation"
	"racklore/internal/secret"
)

const (
	maxObjects = 10_000
	maxText    = 200
	// So lange gilt ein abgemeldetes Gerät nur als ausgeschaltet. UniFi nennt ausschließlich verbundene.
	keepAway = 30 * 24 * time.Hour
)

type Link struct {
	Type relation.Type `json:"type"`
	Ref  string        `json:"ref"` // Ziel in derselben Quelle
	Note string        `json:"note,omitempty"`
}

// Object ist, was eine Quelle über ein Gerät, einen Container oder ein Netz weiß.
type Object struct {
	Ref    string `json:"ref"`  // bleibt über Scans hinweg gleich
	Kind   string `json:"kind"` // ID des vorgeschlagenen Eintragstyps
	Name   string `json:"name"`
	Online bool   `json:"online"`
	// Loose: Die Quelle sieht nur eine Adresse und rät den Typ. Eine genauere Quelle hat Vorrang.
	Loose bool `json:"loose,omitempty"`
	// Away: Das Gerät darf zeitweise fehlen, ohne als verschwunden zu gelten.
	Away bool `json:"away,omitempty"`
	// Fleeting: Die Adresse wechselt vermutlich. Allein wird so ein Gerät nie vorgeschlagen, es ergänzt nur andere Quellen.
	Fleeting bool                `json:"fleeting,omitempty"`
	Fields   map[string]string   `json:"fields,omitempty"` // in der gespeicherten Form der Feldarten
	NICs     []network.Interface `json:"nics,omitempty"`
	Ports    []network.Port      `json:"ports,omitempty"`
	Links    []Link              `json:"links,omitempty"`
	// Partial: Einzelheiten ließen sich gerade nicht lesen. Dann gilt der letzte bekannte Stand weiter.
	Partial bool `json:"-"`
}

// Hint ist ein Hinweis zu einem gelungenen Scan. Den Text dazu hat die Oberfläche.
type Hint struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

type snapshot struct {
	version string
	objects []Object
	hints   []Hint
}

func (s *snapshot) hint(code string, count int) {
	if count > 0 {
		s.hints = append(s.hints, Hint{code, count})
	}
}

// Item ist ein Objekt einer Quelle samt seiner Zuordnung.
type Item struct {
	Object
	SourceID     string
	SourceKind   string
	SourceName   string
	NodeID       string // leer: keinem Eintrag zugeordnet
	Ignored      bool
	FirstSeen    time.Time
	LastSeen     time.Time
	MissingSince time.Time // Nullwert: beim letzten Scan vorhanden
}

func (i *Item) key() string { return i.SourceID + "|" + i.Ref }

// Identity ist, woran sich ein bestehender Eintrag wiedererkennen lässt.
type Identity struct {
	ID, ParentID, Title, Slug, TypeID string
	MACs, IPs                         []string
	VLAN, CIDR                        string
}

// Value beschreibt eine Angabe eines Eintrags aus Sicht der Erkennung.
type Value struct {
	Applied *string // zuletzt eingetragen; nil: noch nie
	Found   string  // abweichend vorgefunden; leer: keine Abweichung
}

type AutoRelation struct {
	Source, Target string
	Type           relation.Type
	Origin         string // Quelle
	RelationID     string // leer: von jemandem entfernt
	Note           string // an der Beziehung, nur beim Lesen gefüllt
}

type Tx interface {
	Sources() ([]Source, error)
	SaveSource(Source) error
	DeleteSource(id string) error
	RecordScan(Source) error

	// FoundItems liefert die Objekte einer oder, ohne sourceID, aller Quellen.
	FoundItems(sourceID string) ([]*Item, error)
	SaveItem(*Item) error
	SeenItems(sourceID string, refs []string, at time.Time) error
	DeleteItems(sourceID string, refs []string) error
	AssignItem(sourceID, ref, nodeID string) error
	IgnoreItem(sourceID, ref string, ignored bool) error

	// Identities liefert alle nicht gelöschten Einträge.
	Identities() ([]Identity, error)

	Values(nodeID string) (map[string]Value, error)
	Deviations() (map[string]map[string]string, error)
	ReplaceValues(nodeID string, values map[string]Value) error

	RelationKeys() (map[relation.Relation]string, error)
	AutoRelations() ([]AutoRelation, error)
	SaveAutoRelation(AutoRelation) error
	DeleteAutoRelation(AutoRelation) error

	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewDiscovery(ctx context.Context, fn func(Tx) error) error
	UpdateDiscovery(ctx context.Context, fn func(Tx) error) error
}

// Announce meldet einen Vorgang an die eingerichteten Ziele.
type Announce func(ctx context.Context, event, detail string) error

type Service struct {
	ctx       context.Context // endet mit dem Server und bricht laufende Scans ab
	store     Store
	nodes     *node.Service
	relations *relation.Service
	types     *entrytype.Service
	box       *secret.Box
	guard     *outbound.Guard
	announce  Announce
	log       *slog.Logger
	now       func() time.Time

	apply   sync.Mutex // Abgleich mit den Einträgen, immer nur einer
	mu      sync.Mutex
	running map[string]bool
	wg      sync.WaitGroup
}

func NewService(ctx context.Context, s Store, nodes *node.Service, relations *relation.Service, types *entrytype.Service,
	box *secret.Box, guard *outbound.Guard, announce Announce, log *slog.Logger) *Service {
	return &Service{ctx: ctx, store: s, nodes: nodes, relations: relations, types: types, box: box, guard: guard, announce: announce, log: log,
		now: time.Now, running: map[string]bool{}}
}

// system handelt für die Erkennung selbst. Im Verlauf steht dann kein Benutzer.
var system = access.NewViewer("", access.Grants{Admin: true})

// clean macht fremden Text ungefährlich für Listen und Titel.
func clean(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxText {
		s = strings.TrimSpace(string([]rune(s)[:maxText]))
	}
	return s
}
