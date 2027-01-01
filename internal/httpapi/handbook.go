package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/entrytype"
	"racklore/internal/inventory"
	"racklore/internal/node"
	"racklore/internal/relation"
	"racklore/internal/transfer"
)

type handbookInput struct {
	Tag         string `query:"tag" maxLength:"64" doc:"Einträge mit diesem Schlagwort zusätzlich zu den Runbooks aufnehmen"`
	Identifiers bool   `query:"identifiers" doc:"MAC-Adressen und Seriennummern mitliefern"`
}

type rackPlaceBody struct {
	inventory.Placement
	Rack     string `json:"rack"`
	Location string `json:"location"`
}

type handbookEntry struct {
	inventory.ListedEntry
	MACs  []string       `json:"macs" nullable:"false" doc:"nur mit identifiers"`
	Hosts []string       `json:"hosts" nullable:"false" doc:"worauf es läuft"`
	Place *rackPlaceBody `json:"place,omitempty"`
}

type outageStep struct {
	ID     string          `json:"id"`
	Title  string          `json:"title"`
	Effect relation.Effect `json:"effect" enum:"outage,unreachable,disconnected,unclear,backup"`
}

type outageBody struct {
	Entry    DeviceBody   `json:"entry"`
	Steps    []outageStep `json:"steps" nullable:"false" doc:"möglicherweise betroffene Einträge"`
	Hidden   int          `json:"hidden" doc:"direkt betroffene Einträge ohne Zugriff"`
	Unplaced int          `json:"unplaced" doc:"Einträge ohne eingetragene Anbindung"`
	Cabled   bool         `json:"cabled" doc:"false: ohne Internetanschluss und Kabel zählen nur Beziehungen"`
}

type guideBody struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	TypeID    string    `json:"typeId"`
	HTML      string    `json:"html" doc:"serverseitig bereinigt"`
	Markdown  string    `json:"markdown" doc:"mit eingesetzten Bausteinen und Verweisen als gewöhnliche Links"`
	Secrets   int       `json:"secrets" doc:"vermutete Zugangsdaten im Text"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type handbookOutput struct {
	Body struct {
		CreatedAt  time.Time          `json:"createdAt"`
		Incomplete bool               `json:"incomplete" doc:"der Benutzer darf nicht alle Einträge sehen"`
		Boot       bootBody           `json:"boot"`
		Topology   topologyBody       `json:"topology"`
		Networks   inventory.Networks `json:"networks"`
		Devices    []handbookEntry    `json:"devices" nullable:"false" doc:"Hosts, Geräte und eigene Infrastruktur-Typen"`
		Services   []handbookEntry    `json:"services" nullable:"false" doc:"VMs, LXCs, Container und Dienste"`
		Outages    []outageBody       `json:"outages" nullable:"false" doc:"für jeden Host, Router und Switch"`
		Guides     []guideBody        `json:"guides" nullable:"false"`
	}
}

type csvInput struct {
	FilterQuery
	Sort      string   `query:"sort" maxLength:"64" default:"title" doc:"wie bei /entries"`
	Desc      bool     `query:"desc"`
	Columns   []string `query:"columns" maxItems:"60" doc:"wie in gespeicherten Ansichten, mit Komma getrennt; leer: alle"`
	Separator string   `query:"separator" default:"semicolon" enum:"semicolon,comma,tab" doc:"deutsches Excel erwartet semicolon"`
	Language  string   `query:"language" default:"de" enum:"de,en" doc:"Sprache der Spaltenköpfe und Auswahlwerte"`
}

const serialField = "serial"

func (s *Server) registerHandbook() {
	tags := []string{"export"}

	secured(s, huma.Operation{OperationID: "get-handbook", Method: http.MethodGet, Path: "/handbook", Tags: tags,
		Summary: "Alle Kapitel des Notfall-Handbuchs"}, s.handbook)
	secured(s, huma.Operation{OperationID: "export-entries-csv", Method: http.MethodGet, Path: "/entries.csv", Tags: tags,
		Summary: "Alle Treffer eines Filters als CSV-Datei"},
		func(ctx context.Context, v access.Viewer, in *csvInput) (*huma.StreamResponse, error) {
			b, err := s.entriesCSV(ctx, v, in)
			if err != nil {
				return nil, err
			}
			return s.sendBundle(b), nil
		})
}

// handbook stellt die Kapitel aus den vorhandenen Diensten zusammen. Jeder prüft die Rechte selbst.
func (s *Server) handbook(ctx context.Context, v access.Viewer, in *handbookInput) (*handbookOutput, error) {
	report, err := s.cables.Report(ctx, v)
	if err != nil {
		return nil, err
	}
	networks, err := s.inventory.Networks(ctx, v)
	if err != nil {
		return nil, err
	}
	racks, err := s.inventory.Racks(ctx, v)
	if err != nil {
		return nil, err
	}
	types, err := s.types.List(ctx)
	if err != nil {
		return nil, err
	}
	entries, _, err := s.inventory.Items(ctx, v, inventory.Filter{}, inventory.Order{By: inventory.SortTitle}, inventory.Everything)
	if err != nil {
		return nil, err
	}
	macs := map[string][]string{}
	if in.Identifiers {
		if macs, err = s.inventory.MACs(ctx, v); err != nil {
			return nil, err
		}
	}

	places := map[string]*rackPlaceBody{}
	for _, r := range racks {
		for _, slot := range r.Slots {
			if slot.Entry != nil {
				places[slot.Entry.ID] = &rackPlaceBody{Placement: slot.Placement, Rack: r.Entry.Title, Location: r.Location}
			}
		}
	}
	chapters := map[string]chapter{}
	for _, t := range types {
		chapters[t.ID] = chapterOf(t)
	}

	out := &handbookOutput{}
	b := &out.Body
	b.CreatedAt, b.Incomplete = time.Now().UTC(), report.Concealed
	b.Boot, b.Topology, b.Networks = toBoot(v, report.Boot), toTopology(v, report.Topology), networks
	b.Devices, b.Services, b.Outages = []handbookEntry{}, []handbookEntry{}, make([]outageBody, len(report.Outages))
	var guides []string
	for _, e := range entries {
		if e.Status == "retired" || e.Status == "planned" {
			continue // steht nicht im Schrank und hilft im Notfall nicht
		}
		if e.TypeID == "runbook" || in.Tag != "" && slices.Contains(e.Tags, in.Tag) {
			guides = append(guides, e.ID)
		}
		where := chapters[e.TypeID]
		if where == chapterNone {
			continue
		}
		if !in.Identifiers {
			delete(e.Fields, serialField)
		}
		row := handbookEntry{ListedEntry: e, MACs: list(macs[e.ID]), Hosts: list(report.Hosts[e.ID]), Place: places[e.ID]}
		if where == chapterServices {
			b.Services = append(b.Services, row)
		} else {
			b.Devices = append(b.Devices, row)
		}
	}
	for i, o := range report.Outages {
		steps := make([]outageStep, len(o.Steps))
		for j, step := range o.Steps {
			steps[j] = outageStep{step.Node.ID, step.Node.Title, step.Effect}
		}
		b.Outages[i] = outageBody{Entry: toDevice(v, o.Device), Steps: steps, Hidden: o.Hidden, Unplaced: o.Unplaced, Cabled: o.Cabled}
	}

	texts, err := s.nodes.Texts(ctx, v, guides)
	if err != nil {
		return nil, err
	}
	b.Guides = make([]guideBody, len(texts))
	for i, t := range texts {
		if b.Guides[i], err = s.toGuide(t); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type chapter int

const (
	chapterNone chapter = iota
	chapterDevices
	chapterServices
)

// chapterOf ordnet Typen den beiden Bestandskapiteln zu. Netze stehen im IP-Plan. Eigene Infrastruktur-Typen
// gelten als Geräte, sonst fehlten sie unbemerkt.
func chapterOf(t entrytype.Type) chapter {
	switch t.ID {
	case "vm", "lxc", "container", "service":
		return chapterServices
	case "host", "device":
		return chapterDevices
	}
	if !t.Builtin && t.Category == entrytype.CategoryInfra {
		return chapterDevices
	}
	return chapterNone
}

func (s *Server) toGuide(t node.Text) (guideBody, error) {
	html, err := content.HTML(t.Body, content.Context{Links: linkTargets(t.Links), Snippets: t.Snippets})
	if err != nil {
		return guideBody{}, err
	}
	// Mit eingerichteter Adresse führen die Verweise auch aus der Datei zurück in die Anwendung.
	text := content.RewriteDestinations(content.ExpandSnippets(t.Body, t.Snippets), func(d content.Dest) (content.NewDest, bool) {
		if id := d.EntryID(); id != "" {
			return content.NewDest{URL: s.cfg.BaseURL + "/e/" + id}, true
		}
		if id := d.FileID(); id != "" {
			return content.NewDest{URL: s.cfg.BaseURL + "/files/" + id}, s.cfg.BaseURL != ""
		}
		return content.NewDest{}, false
	})
	return guideBody{ID: t.ID, Title: t.Title, Slug: t.Slug, TypeID: t.TypeID, HTML: html, Markdown: text, Secrets: t.Secrets, UpdatedAt: t.UpdatedAt}, nil
}

// entriesCSV schreibt die gewählten Spalten der Tabelle oder, ohne Auswahl, alle.
func (s *Server) entriesCSV(ctx context.Context, v access.Viewer, in *csvInput) (transfer.Bundle, error) {
	entries, _, err := s.inventory.Items(ctx, v, inventory.Filter(in.FilterQuery), inventory.Order{By: in.Sort, Desc: in.Desc}, inventory.Everything)
	if err != nil {
		return transfer.Bundle{}, err
	}
	types, err := s.types.List(ctx)
	if err != nil {
		return transfer.Bundle{}, err
	}
	labels, err := s.labels(in.Language)
	if err != nil {
		return transfer.Bundle{}, err
	}
	nodes, err := s.nodes.Tree(ctx, v)
	if err != nil {
		return transfer.Bundle{}, err
	}
	titles := make(map[string]string, len(nodes))
	for _, n := range nodes {
		titles[n.ID] = n.Title
	}
	return transfer.CSV(entries, transfer.CSVOptions{Types: types, Type: in.Type, Separator: in.Separator, Language: in.Language, Labels: labels, Titles: titles, Columns: in.Columns}), nil
}
