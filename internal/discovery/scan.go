package discovery

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"racklore/internal/access"
	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/notify"
	"racklore/internal/problem"
	"racklore/internal/relation"
)

const (
	EventNew    = notify.DiscoveryNew
	EventFailed = notify.SourceFailed

	scanTimeout = 5 * time.Minute
	failsBefore = 2 // ein einzelner Aussetzer ist keine Meldung wert
)

// scan liest eine Quelle, merkt sich den Stand und gleicht die Einträge ab.
func (s *Service) scan(ctx context.Context, id string) error {
	var src Source
	err := s.store.ViewDiscovery(ctx, func(tx Tx) error {
		all, err := tx.Sources()
		if err == nil {
			src, err = find(all, id)
		}
		return err
	})
	if err != nil {
		return err
	}
	token := []byte{}
	var snap *snapshot
	if len(src.Secret) > 0 {
		if token, err = s.box.Open(purpose(id), src.Secret); err != nil {
			err = errSecret
		}
	}
	if err == nil {
		limited, cancel := context.WithTimeout(ctx, scanTimeout)
		snap, err = s.collect(limited, src, string(token))
		cancel()
	}
	if ctx.Err() != nil {
		return nil // der Server wird beendet, der Versuch zählt nicht
	}
	now := s.now()
	if err != nil {
		s.log.WarnContext(ctx, "quelle nicht gelesen", "quelle", src.Name, "fehler", err)
		return s.recordFailure(ctx, src, reason(err), now)
	}

	first := src.SucceededAt.IsZero()
	s.apply.Lock()
	defer s.apply.Unlock()
	fresh := map[string]bool{}
	err = s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		all, err := tx.Sources()
		if err != nil {
			return err
		}
		current, err := find(all, id)
		if errors.Is(err, problem.ErrNotFound) {
			return nil // inzwischen gelöscht
		}
		if err != nil {
			return err
		}
		if !slices.Equal(current.Config.URLs, src.Config.URLs) || current.Config.Site != src.Config.Site {
			return nil // inzwischen ein anderer Server, der nächste Lauf steht schon an
		}
		if fresh, err = remember(tx, id, snap.objects, now); err != nil {
			return err
		}
		current.ScannedAt, current.SucceededAt, current.Error, current.Fails, current.Hints = now, now, "", 0, snap.hints
		current.NextAt = now.Add(time.Duration(current.Interval) * time.Second)
		return tx.RecordScan(current)
	})
	if err != nil {
		return err
	}
	found, err := s.reconcile(ctx, fresh)
	if err != nil || first || found == 0 {
		return err // beim ersten Mal ist alles neu, das ist keine Nachricht
	}
	return s.announce(ctx, EventNew, strconv.Itoa(found))
}

func (s *Service) recordFailure(ctx context.Context, src Source, why string, now time.Time) error {
	err := s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		all, err := tx.Sources()
		if err != nil {
			return err
		}
		if src, err = find(all, src.ID); err != nil {
			return err
		}
		src.ScannedAt, src.Error, src.Fails = now, why, src.Fails+1
		src.NextAt = now.Add(time.Duration(src.Interval) * time.Second)
		return tx.RecordScan(src)
	})
	if errors.Is(err, problem.ErrNotFound) {
		return nil
	}
	if err != nil || src.Fails != failsBefore || src.Interval == 0 {
		return err
	}
	return s.announce(ctx, EventFailed, src.Name)
}

// remember vergleicht den Scan mit dem letzten Stand und liefert die neuen Objekte.
func remember(tx Tx, sourceID string, objects []Object, now time.Time) (fresh map[string]bool, err error) {
	old, err := tx.FoundItems(sourceID)
	if err != nil {
		return nil, err
	}
	previous := make(map[string]*Item, len(old))
	for _, i := range old {
		previous[i.Ref] = i
	}
	used := map[string]string{} // Adresse → Objekt, das sie gerade hat
	for _, o := range objects {
		for _, ip := range ips(o.NICs) {
			used[ip] = o.Ref
		}
	}
	free := func(ref string, list []string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(ip string) bool { return used[ip] != "" && used[ip] != ref })
	}

	fresh = map[string]bool{}
	present := map[string]bool{}
	var unchanged []string
	for _, o := range objects {
		if present[o.Ref] {
			continue
		}
		present[o.Ref] = true
		p := previous[o.Ref]
		if p == nil {
			i := &Item{Object: o, SourceID: sourceID, FirstSeen: now, LastSeen: now}
			fresh[i.key()] = true
			if err := tx.SaveItem(i); err != nil {
				return nil, err
			}
			continue
		}
		if o.Partial {
			if len(o.NICs) == 0 {
				o.NICs = p.NICs
			}
			if len(o.Links) == 0 {
				o.Links = p.Links
			}
		}
		// Ausgeschaltete Maschinen nennen keine Adressen, sie behalten die letzten.
		for i, nic := range o.NICs {
			if len(nic.Addresses) > 0 || nic.MAC == "" {
				continue
			}
			if k := slices.IndexFunc(p.NICs, func(n network.Interface) bool { return n.MAC == nic.MAC }); k >= 0 {
				o.NICs[i].Addresses = free(o.Ref, p.NICs[k].Addresses)
			}
		}
		if p.MissingSince.IsZero() && sameObject(p.Object, o) {
			unchanged = append(unchanged, o.Ref)
			continue
		}
		p.Object, p.LastSeen, p.MissingSince = o, now, time.Time{}
		if err := tx.SaveItem(p); err != nil {
			return nil, err
		}
	}

	var gone []string
	for _, p := range old {
		if present[p.Ref] {
			continue
		}
		away := p.Away && now.Sub(p.LastSeen) < keepAway
		if !away && p.NodeID == "" && !p.Ignored {
			gone = append(gone, p.Ref) // nur ein Vorschlag, den es nicht mehr gibt
			continue
		}
		next := *p
		next.Online = false
		next.NICs = slices.Clone(p.NICs)
		for i := range next.NICs {
			next.NICs[i].Addresses = free(p.Ref, next.NICs[i].Addresses)
		}
		if !away && p.MissingSince.IsZero() {
			next.MissingSince = now
		}
		if sameObject(p.Object, next.Object) && next.MissingSince.Equal(p.MissingSince) {
			continue
		}
		if err := tx.SaveItem(&next); err != nil {
			return nil, err
		}
	}
	if err := tx.DeleteItems(sourceID, gone); err != nil {
		return nil, err
	}
	return fresh, tx.SeenItems(sourceID, unchanged, now)
}

func sameObject(a, b Object) bool {
	return a.Kind == b.Kind && a.Name == b.Name && a.Online == b.Online && a.Loose == b.Loose && a.Away == b.Away && a.Fleeting == b.Fleeting && maps.Equal(a.Fields, b.Fields) &&
		slices.Equal(a.Ports, b.Ports) && slices.Equal(a.Links, b.Links) &&
		slices.EqualFunc(a.NICs, b.NICs, func(x, y network.Interface) bool {
			return x.Name == y.Name && x.MAC == y.MAC && addresses(x.Addresses) == addresses(y.Addresses)
		})
}

// state ist der Stand aller Quellen und Einträge zu einem Zeitpunkt.
type state struct {
	items   []*Item
	groups  []*group
	issues  []Issue
	entries map[string]Identity
}

func load(tx Tx) (st state, err error) {
	if st.items, err = tx.FoundItems(""); err != nil || len(st.items) == 0 {
		return st, err
	}
	entries, err := tx.Identities()
	if err != nil {
		return st, err
	}
	st.entries = make(map[string]Identity, len(entries))
	for _, e := range entries {
		st.entries[e.ID] = e
	}
	st.groups, st.issues = combine(st.items, entries)
	st.groups = slices.DeleteFunc(st.groups, (*group).fleeting)
	return st, nil
}

// reconcile ordnet neue Objekte bereits übernommenen Einträgen zu und bringt diese auf den gelesenen Stand.
// Es liefert, wie viele neue Vorschläge dazugekommen sind. Der Aufrufer hält s.apply.
func (s *Service) reconcile(ctx context.Context, fresh map[string]bool) (count int, err error) {
	var st state
	err = s.store.UpdateDiscovery(ctx, func(tx Tx) error {
		if st, err = load(tx); err != nil {
			return err
		}
		for _, g := range st.groups {
			if len(g.nodes) != 1 || g.ignored() {
				continue
			}
			for _, i := range g.items {
				if i.NodeID == "" {
					i.NodeID = g.nodes[0]
					if err := tx.AssignItem(i.SourceID, i.Ref, i.NodeID); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, g := range st.groups {
		if len(g.nodes) == 0 && !g.ignored() && !slices.ContainsFunc(g.items, func(i *Item) bool { return !fresh[i.key()] }) {
			count++
		}
	}
	return count, s.applyAll(ctx, st)
}

func byNode(items []*Item) map[string][]*Item {
	out := map[string][]*Item{}
	for _, i := range items {
		if i.NodeID != "" {
			out[i.NodeID] = append(out[i.NodeID], i)
		}
	}
	for _, list := range out {
		slices.SortStableFunc(list, func(a, b *Item) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.key(), b.key())) })
	}
	return out
}

func (s *Service) applyAll(ctx context.Context, st state) error {
	linked := byNode(st.items)
	for _, id := range slices.Sorted(maps.Keys(linked)) {
		if _, ok := st.entries[id]; !ok {
			continue // liegt im Papierkorb
		}
		if err := s.sync(ctx, system, id, want(linked[id]), ""); err != nil {
			if ctx.Err() != nil {
				return err
			}
			// Ein einzelner Eintrag, etwa mit einem inzwischen ungültigen Feld, hält die übrigen nicht auf.
			s.log.WarnContext(ctx, "eintrag nicht abgeglichen", "eintrag", id, "fehler", err)
		}
	}
	return s.syncRelations(ctx, st)
}

// sync gleicht einen Eintrag ab. Bricht es dazwischen ab, erkennt der nächste Lauf den schon eingetragenen Wert wieder.
func (s *Service) sync(ctx context.Context, v access.Viewer, id string, w wanted, force string) error {
	var known, next map[string]Value
	if err := s.store.ViewDiscovery(ctx, func(tx Tx) (err error) { known, err = tx.Values(id); return err }); err != nil {
		return err
	}
	// Erst nur lesen: Bei fast jedem Lauf hat sich nichts geändert.
	e, err := s.nodes.Entry(ctx, v, id)
	if err != nil {
		return err
	}
	t, err := s.typeOf(ctx, e.TypeID)
	if err != nil {
		return err
	}
	next, changed := merge(&e, t, w, known, force)
	if changed {
		if err := s.nodes.Merge(ctx, v, id, func(e *node.Entry, t entrytype.Type) (changed bool) {
			next, changed = merge(e, t, w, known, force)
			return changed
		}); err != nil {
			return err
		}
	}
	if maps.EqualFunc(known, next, sameValue) {
		return nil
	}
	return s.store.UpdateDiscovery(ctx, func(tx Tx) error { return tx.ReplaceValues(id, next) })
}

func sameValue(a, b Value) bool {
	return a.Found == b.Found && (a.Applied == nil) == (b.Applied == nil) && (a.Applied == nil || *a.Applied == *b.Applied)
}

func (s *Service) typeOf(ctx context.Context, id string) (entrytype.Type, error) {
	list, err := s.types.List(ctx)
	if err != nil {
		return entrytype.Type{}, err
	}
	if i := slices.IndexFunc(list, func(t entrytype.Type) bool { return t.ID == id }); i >= 0 {
		return list[i], nil
	}
	return entrytype.Type{}, problem.ErrNotFound
}

type edge struct {
	source, target string
	kind           relation.Type
}

// desired sind die Beziehungen, die sich aus den Quellen zwischen übernommenen Einträgen ergeben.
func desired(st state) (out map[edge]AutoRelation, notes map[edge]string) {
	out, notes = map[edge]AutoRelation{}, map[edge]string{}
	index := make(map[string]*Item, len(st.items))
	for _, i := range st.items {
		index[i.key()] = i
	}
	guests := map[string]bool{}
	for _, i := range st.items {
		if i.NodeID != "" && !i.Loose && (i.Kind == "vm" || i.Kind == "lxc") {
			guests[i.NodeID] = true
		}
	}
	// target ist das übernommene Gerät am anderen Ende, sonst nil.
	target := func(i *Item, l Link) *Item {
		to := index[i.SourceID+"|"+l.Ref]
		if to == nil || to.NodeID == "" || to.NodeID == i.NodeID {
			return nil
		}
		if _, ok := st.entries[to.NodeID]; !ok {
			return nil
		}
		return to
	}
	// Die FRITZ!Box sieht fremde Switches nicht und hängt alles dahinter an sich selbst. UniFi kennt den Switch.
	placed := map[string]bool{}
	for _, i := range st.items {
		if i.SourceKind == KindUnifi && slices.ContainsFunc(i.Links, func(l Link) bool { return l.Type == relation.ConnectedTo && target(i, l) != nil }) {
			placed[i.NodeID] = true
		}
	}
	for _, i := range st.items {
		if _, ok := st.entries[i.NodeID]; !ok {
			continue
		}
		for _, l := range i.Links {
			to := target(i, l)
			if to == nil || i.SourceKind == KindFritz && l.Type == relation.ConnectedTo && placed[i.NodeID] {
				continue
			}
			// UniFi sieht auch VMs am Switch. Verbunden ist aber der Host, auf dem sie laufen.
			if i.Loose && l.Type == relation.ConnectedTo && guests[i.NodeID] {
				continue
			}
			e := edge{i.NodeID, to.NodeID, l.Type}
			if l.Type == relation.ConnectedTo && e.source > e.target {
				e.source, e.target = e.target, e.source
			}
			if _, ok := out[e]; !ok {
				out[e], notes[e] = AutoRelation{Source: e.source, Target: e.target, Type: e.kind, Origin: i.SourceID}, l.Note
			}
		}
	}
	return out, notes
}

// contradicted nennt gefundene Träger, denen eine von Hand gesetzte Angabe widerspricht, mit dem Eintrag, der dort steht.
// Etwas läuft nur an einem Ort. Die eigene Angabe gilt, der Fund wird zum Hinweis.
func contradicted(wanted map[edge]AutoRelation, auto []AutoRelation, existing map[relation.Relation]string) map[edge]string {
	own, known := map[string]bool{}, map[edge]bool{}
	for _, a := range auto {
		own[a.RelationID] = true
		known[edge{a.Source, a.Target, a.Type}] = true
	}
	manual := map[string]string{}
	for r, id := range existing {
		if r.Type == relation.RunsOn && !own[id] {
			manual[r.SourceID] = max(manual[r.SourceID], r.TargetID)
		}
	}
	out := map[edge]string{}
	for e := range wanted {
		same := existing[relation.Relation{SourceID: e.source, TargetID: e.target, Type: e.kind}] != ""
		if host := manual[e.source]; e.kind == relation.RunsOn && host != "" && !same && !known[e] {
			out[e] = host
		}
	}
	return out
}

// refreshNote ergänzt, wie ein Gerät angeschlossen ist. Was jemand selbst geschrieben hat, bleibt.
func (s *Service) refreshNote(ctx context.Context, a AutoRelation, note string) error {
	if a.RelationID == "" || a.Type != relation.ConnectedTo || note == "" || note == a.Note || a.Note != "" && !viaNote.MatchString(a.Note) {
		return nil
	}
	if err := s.relations.SetNote(ctx, system, a.RelationID, note); err != nil && !errors.Is(err, problem.ErrNotFound) {
		return err
	}
	return nil
}

// syncRelations legt fehlende Beziehungen an und entfernt überholte, soweit sie von der Erkennung stammen.
func (s *Service) syncRelations(ctx context.Context, st state) error {
	var auto []AutoRelation
	var existing map[relation.Relation]string
	if err := s.store.ViewDiscovery(ctx, func(tx Tx) (err error) {
		if auto, err = tx.AutoRelations(); err != nil {
			return err
		}
		existing, err = tx.RelationKeys()
		return err
	}); err != nil {
		return err
	}
	wantedEdges, notes := desired(st)
	other := contradicted(wantedEdges, auto, existing)
	known := map[edge]bool{}
	for _, a := range auto {
		e := edge{a.Source, a.Target, a.Type}
		known[e] = true
		if _, ok := wantedEdges[e]; ok {
			if err := s.refreshNote(ctx, a, notes[e]); err != nil {
				return err
			}
			continue
		}
		if _, ok := st.entries[a.Source]; !ok {
			continue // im Papierkorb; nach dem Wiederherstellen soll sie noch da sein
		}
		if _, ok := st.entries[a.Target]; !ok {
			continue
		}
		if a.RelationID != "" {
			if err := s.relations.Delete(ctx, system, a.RelationID); err != nil && !errors.Is(err, problem.ErrNotFound) {
				return err
			}
		}
		if err := s.store.UpdateDiscovery(ctx, func(tx Tx) error { return tx.DeleteAutoRelation(a) }); err != nil {
			return err
		}
	}
	for e, a := range wantedEdges {
		if known[e] || existing[relation.Relation{SourceID: e.source, TargetID: e.target, Type: e.kind}] != "" || other[e] != "" {
			continue // schon da, vielleicht von Hand angelegt, oder bewusst entfernt
		}
		r, err := s.relations.Create(ctx, system, relation.Relation{SourceID: e.source, TargetID: e.target, Type: e.kind, Note: notes[e]})
		if errors.As(err, new(problem.Validation)) || errors.Is(err, problem.ErrNotFound) {
			continue // jemand war gleichzeitig schneller
		}
		if err != nil {
			return err
		}
		a.RelationID = r.ID
		if err := s.store.UpdateDiscovery(ctx, func(tx Tx) error { return tx.SaveAutoRelation(a) }); err != nil {
			return err
		}
	}
	return nil
}
