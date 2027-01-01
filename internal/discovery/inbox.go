package discovery

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/node"
	"racklore/internal/problem"
	"racklore/internal/relation"
)

// Origin nennt eine Quelle, die etwas gesehen hat.
type Origin struct {
	SourceID, Name, Kind string
	Online               bool
	LastSeen             time.Time
	MissingSince         time.Time
}

// Proposal ist ein Fund, der noch keinem Eintrag zugeordnet ist.
type Proposal struct {
	Key        string // bezeichnet das führende Objekt
	Title      string
	TypeID     string
	DeviceType string
	Vendor     string
	Detail     string // Image, Modell oder Subnetz
	MACs, IPs  []string
	On         string // Name dessen, worauf es läuft
	Online     bool
	Ignored    bool
	FirstSeen  time.Time
	ParentID   string // vorgeschlagener Ordner
	Match      *Identity
	Reason     string // woran Match erkannt wurde
	Origins    []Origin
}

type Deviation struct {
	Entry Identity
	Key   string
	Found string
}

type Missing struct {
	Entry Identity
	Name  string
	Since time.Time
}

type Inbox struct {
	Proposals  []Proposal
	Deviations []Deviation
	Missing    []Missing
	Issues     []Issue
	Entries    map[string]Identity // zu den Widersprüchen
}

func origin(i *Item) Origin {
	return Origin{i.SourceID, i.SourceName, i.SourceKind, i.Online, i.LastSeen, i.MissingSince}
}

// folders schlägt je Typ den Ordner vor, in dem schon die meisten Einträge dieser Art liegen.
func folders(entries map[string]Identity) map[string]string {
	count := map[string]map[string]int{}
	for _, e := range entries {
		if count[e.TypeID] == nil {
			count[e.TypeID] = map[string]int{}
		}
		count[e.TypeID][e.ParentID]++
	}
	out := map[string]string{}
	for typeID, parents := range count {
		for _, id := range slices.Sorted(maps.Keys(parents)) {
			if best, ok := out[typeID]; !ok || parents[id] > parents[best] {
				out[typeID] = id
			}
		}
	}
	// Gibt es von einer Art noch nichts, liegt sie am besten bei Verwandtem statt ganz oben.
	for _, kin := range [][]string{{"container", "lxc", "vm"}, {"storage", "container", "lxc", "vm"}, {"lxc", "vm"}, {"vm", "lxc"}, {"device", "host"}, {"host", "device"}} {
		for _, k := range kin[1:] {
			if _, ok := out[kin[0]]; !ok && count[k] != nil {
				out[kin[0]] = out[k]
			}
		}
	}
	return out
}

func proposals(st state) []Proposal {
	out := []Proposal{}
	index := make(map[string]*group, len(st.items))
	for _, g := range st.groups {
		for _, i := range g.items {
			index[i.key()] = g
		}
	}
	parents := folders(st.entries)
	for _, g := range st.groups {
		if len(g.nodes) > 0 {
			continue
		}
		m, w := g.main(), g.wanted()
		p := Proposal{Key: m.key(), Title: m.Name, TypeID: m.Kind, Ignored: g.ignored(), FirstSeen: m.FirstSeen, ParentID: parents[m.Kind],
			MACs: macs(w.nics), IPs: ips(w.nics), Match: g.match, Reason: g.reason}
		p.DeviceType, p.Vendor = g.guess()
		p.Detail = cmp.Or(w.fields["image"], w.fields["model"], w.fields["cidr"])
		for _, i := range g.items {
			p.Online = p.Online || i.Online
			p.Origins = append(p.Origins, origin(i))
			if i.FirstSeen.Before(p.FirstSeen) {
				p.FirstSeen = i.FirstSeen
			}
			for _, l := range i.Links {
				if on := index[i.SourceID+"|"+l.Ref]; on != nil && l.Type == relation.RunsOn && p.On == "" {
					p.On = on.main().Name
				}
			}
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Proposal) int {
		return cmp.Or(cmp.Compare(order(a.TypeID), order(b.TypeID)), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func order(typeID string) int {
	return slices.Index([]string{"network", "host", "device", "vm", "lxc", "container", "storage"}, typeID)
}

func (s *Service) Inbox(ctx context.Context, v access.Viewer) (in Inbox, err error) {
	if !v.IsAdmin() {
		return in, problem.ErrForbidden
	}
	var st state
	var found map[string]map[string]string
	var auto []AutoRelation
	var existing map[relation.Relation]string
	if err := s.store.ViewDiscovery(ctx, func(tx Tx) error {
		if st, err = load(tx); err != nil {
			return err
		}
		if found, err = tx.Deviations(); err != nil {
			return err
		}
		if auto, err = tx.AutoRelations(); err != nil {
			return err
		}
		existing, err = tx.RelationKeys()
		return err
	}); err != nil {
		return in, err
	}
	in = Inbox{Proposals: proposals(st), Deviations: []Deviation{}, Missing: []Missing{}, Issues: []Issue{}, Entries: st.entries}
	linked := byNode(st.items)
	for id, keys := range found {
		if e, ok := st.entries[id]; ok && len(linked[id]) > 0 {
			for key, value := range keys {
				in.Deviations = append(in.Deviations, Deviation{e, key, value})
			}
		}
	}
	slices.SortFunc(in.Deviations, func(a, b Deviation) int {
		return cmp.Or(cmp.Compare(a.Entry.Title, b.Entry.Title), cmp.Compare(a.Entry.ID, b.Entry.ID), cmp.Compare(a.Key, b.Key))
	})
	for id, items := range linked {
		e, ok := st.entries[id]
		if since, gone := missing(items); ok && gone {
			in.Missing = append(in.Missing, Missing{e, items[0].Name, since})
		}
	}
	slices.SortFunc(in.Missing, func(a, b Missing) int {
		return cmp.Or(cmp.Compare(a.Entry.Title, b.Entry.Title), cmp.Compare(a.Entry.ID, b.Entry.ID))
	})
	wanted, _ := desired(st)
	hosts := contradicted(wanted, auto, existing)
	for _, e := range slices.SortedFunc(maps.Keys(hosts), func(a, b edge) int { return cmp.Compare(a.source, b.source) }) {
		in.Issues = append(in.Issues, Issue{Code: issueOtherHost, Value: st.entries[e.target].Title, Items: []string{}, Entries: []string{e.source, hosts[e]}})
	}
	for _, i := range st.issues {
		i.Entries = slices.DeleteFunc(slices.Clone(i.Entries), func(id string) bool { _, ok := st.entries[id]; return !ok })
		if i.Code != issueTwoEntries || len(i.Entries) > 1 {
			in.Issues = append(in.Issues, i)
		}
	}
	return in, nil
}

// missing: Verschwunden ist etwas erst, wenn es keine Quelle mehr nennt.
func missing(items []*Item) (since time.Time, gone bool) {
	for _, i := range items {
		if i.MissingSince.IsZero() {
			return time.Time{}, false
		}
		if i.MissingSince.After(since) {
			since = i.MissingSince
		}
	}
	return since, len(items) > 0
}

type Summary struct {
	Sources, Failing, Open, Issues int
}

// Summary zählt für die Navigation und die Übersicht.
func (s *Service) Summary(ctx context.Context, v access.Viewer) (sum Summary, err error) {
	list, err := s.Sources(ctx, v)
	if err != nil || len(list) == 0 {
		return sum, err
	}
	sum.Sources = len(list)
	for _, src := range list {
		if src.Error != "" {
			sum.Failing++
		}
	}
	in, err := s.Inbox(ctx, v)
	for _, p := range in.Proposals {
		if !p.Ignored {
			sum.Open++
		}
	}
	sum.Issues = len(in.Issues)
	return sum, err
}

// Choice sagt, was aus einem Fund werden soll: ein neuer Eintrag oder die Zuordnung zu einem bestehenden.
type Choice struct {
	Key        string
	EntryID    string
	Title      string
	TypeID     string
	DeviceType string
	ParentID   string
}

// Result nennt je Fund den Eintrag oder den Grund, warum es nicht ging.
type Result struct {
	Key, EntryID string
	Err          error
}

const MaxChoices = 1000

// Accept übernimmt Funde. Jeder gilt für sich: Was scheitert, steht im Ergebnis.
func (s *Service) Accept(ctx context.Context, v access.Viewer, choices []Choice) ([]Result, error) {
	if !v.IsAdmin() {
		return nil, problem.ErrForbidden
	}
	if len(choices) > MaxChoices {
		return nil, problem.Invalid("choices", "too_many")
	}
	s.apply.Lock()
	defer s.apply.Unlock()
	var st state
	if err := s.store.ViewDiscovery(ctx, func(tx Tx) (err error) { st, err = load(tx); return err }); err != nil {
		return nil, err
	}
	open := map[string]*group{}
	for _, g := range st.groups {
		if len(g.nodes) == 0 {
			open[g.main().key()] = g
		}
	}
	out := make([]Result, len(choices))
	for i, c := range choices {
		out[i].Key = c.Key
		g := open[c.Key]
		if g == nil {
			out[i].Err = problem.ErrNotFound
			continue
		}
		delete(open, c.Key)
		out[i].EntryID, out[i].Err = s.accept(ctx, v, st, g, c)
		if out[i].Err != nil && !expected(out[i].Err) {
			return nil, out[i].Err
		}
	}
	// Mit den aktuellen Einträgen, damit auch Beziehungen zwischen den gerade angelegten entstehen.
	_, err := s.reconcile(ctx, nil)
	return out, err
}

func expected(err error) bool {
	return errors.As(err, new(problem.Validation)) || errors.Is(err, problem.ErrNotFound) || errors.Is(err, problem.ErrForbidden)
}

func (s *Service) accept(ctx context.Context, v access.Viewer, st state, g *group, c Choice) (id string, err error) {
	m := g.main()
	if id = c.EntryID; id != "" {
		e, ok := st.entries[id]
		if !ok {
			return "", problem.ErrNotFound
		}
		if !compatible(m.Kind, true, e.TypeID) && machines[m.Kind] || !machines[m.Kind] && m.Kind != e.TypeID {
			return "", problem.Invalid("entryId", "invalid_option")
		}
	} else {
		if c.TypeID != m.Kind && !(machines[c.TypeID] && machines[m.Kind]) {
			return "", problem.Invalid("typeId", "invalid_option")
		}
		t, err := s.typeOf(ctx, c.TypeID)
		if err != nil {
			return "", err
		}
		e := node.Entry{Fields: map[string]string{}}
		merge(&e, t, g.wanted(), nil, "")
		if t.Has(entrytype.KindSelect) && (c.TypeID == "host" || c.TypeID == "device") {
			if e.Fields[entrytype.DeviceTypeKey] = c.DeviceType; c.DeviceType == "" {
				delete(e.Fields, entrytype.DeviceTypeKey)
			}
		}
		status := ""
		if slices.ContainsFunc(g.items, func(i *Item) bool { return i.Online }) {
			status = "active"
		}
		created, err := s.nodes.CreateEntry(ctx, v, c.ParentID, c.TypeID, node.Content{Title: c.Title, Status: status, Tags: []string{},
			Fields: e.Fields, Interfaces: e.Interfaces, Ports: e.Ports})
		if err != nil {
			return "", err
		}
		id = created.ID
	}
	return id, s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		for _, i := range g.items {
			if err := tx.IgnoreItem(i.SourceID, i.Ref, false); err != nil {
				return err
			}
			if err := tx.AssignItem(i.SourceID, i.Ref, id); err != nil {
				return err
			}
		}
		return tx.Audit(v.UserID(), "discovery.accept", id, map[string]any{"new": c.EntryID == ""})
	})
}

// Ignore blendet Funde aus oder holt sie zurück.
func (s *Service) Ignore(ctx context.Context, v access.Viewer, keys []string, ignored bool) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	return s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		st, err := load(tx)
		if err != nil {
			return err
		}
		for _, g := range st.groups {
			if len(g.nodes) > 0 || !slices.Contains(keys, g.main().key()) {
				continue
			}
			for _, i := range g.items {
				if err := tx.IgnoreItem(i.SourceID, i.Ref, ignored); err != nil {
					return err
				}
			}
		}
		return tx.Audit(v.UserID(), "discovery.ignore", "", map[string]any{"count": len(keys), "ignored": ignored})
	})
}

// Status ist, was die Erkennung zu einem Eintrag weiß.
type Status struct {
	Origins      []Origin
	Deviations   []Deviation
	MissingSince time.Time
}

func (s *Service) linked(ctx context.Context, id string) (items []*Item, known map[string]Value, err error) {
	err = s.store.ViewDiscovery(ctx, func(tx Tx) error {
		all, err := tx.FoundItems("")
		if err != nil {
			return err
		}
		items = byNode(all)[id]
		known, err = tx.Values(id)
		return err
	})
	return items, known, err
}

// Status vergleicht mit dem Eintrag, wie er gerade ist, nicht wie er beim letzten Scan war.
func (s *Service) Status(ctx context.Context, v access.Viewer, id string) (st Status, err error) {
	st = Status{Origins: []Origin{}, Deviations: []Deviation{}}
	if !v.IsAdmin() {
		return st, problem.ErrForbidden
	}
	items, known, err := s.linked(ctx, id)
	if err != nil || len(items) == 0 {
		return st, err
	}
	e, err := s.nodes.Entry(ctx, v, id)
	if err != nil {
		return st, err
	}
	t, err := s.typeOf(ctx, e.TypeID)
	if err != nil {
		return st, err
	}
	for _, i := range items {
		st.Origins = append(st.Origins, origin(i))
	}
	st.MissingSince, _ = missing(items)
	next, _ := merge(&e, t, want(items), known, "")
	for _, key := range slices.Sorted(maps.Keys(next)) {
		if next[key].Found != "" {
			st.Deviations = append(st.Deviations, Deviation{Key: key, Found: next[key].Found})
		}
	}
	return st, nil
}

// Adopt übernimmt eine abweichende Angabe in den Eintrag. Ab dann hält die Erkennung sie wieder aktuell.
func (s *Service) Adopt(ctx context.Context, v access.Viewer, id, key string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	s.apply.Lock()
	defer s.apply.Unlock()
	items, _, err := s.linked(ctx, id)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return problem.ErrNotFound
	}
	return s.sync(ctx, v, id, want(items), key)
}

// Release löst einen Eintrag von allen Quellen. Er bleibt, wie er ist, und das Gefundene steht wieder im Eingang.
func (s *Service) Release(ctx context.Context, v access.Viewer, id string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	s.apply.Lock()
	defer s.apply.Unlock()
	return s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		all, err := tx.FoundItems("")
		if err != nil {
			return err
		}
		items := byNode(all)[id]
		if len(items) == 0 {
			return problem.ErrNotFound
		}
		for _, i := range items {
			if err := tx.AssignItem(i.SourceID, i.Ref, ""); err != nil {
				return err
			}
		}
		if err := tx.ReplaceValues(id, nil); err != nil {
			return err
		}
		auto, err := tx.AutoRelations()
		if err != nil {
			return err
		}
		for _, a := range auto {
			if a.Source == id || a.Target == id {
				if err := tx.DeleteAutoRelation(a); err != nil { // die Beziehung selbst bleibt und gilt nun als von Hand angelegt
					return err
				}
			}
		}
		return tx.Audit(v.UserID(), "discovery.release", id, nil)
	})
}
