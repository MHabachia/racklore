package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/discovery"
	"racklore/internal/problem"
)

type SourceFields struct {
	Name         string   `json:"name" maxLength:"200"`
	Kind         string   `json:"kind" enum:"proxmox,unifi,docker,opnsense,fritzbox" doc:"steht nach dem Anlegen fest"`
	URLs         []string `json:"urls" nullable:"false" maxItems:"32" doc:"bei einem Proxmox-Cluster mehrere, die erste erreichbare zählt"`
	Fingerprints []string `json:"fingerprints" nullable:"false" maxItems:"32" doc:"SHA-256 bestätigter Zertifikate; leer: von einer bekannten Stelle ausgestellt"`
	Site         string   `json:"site,omitempty" maxLength:"200" doc:"UniFi: Standort, nötig bei mehreren"`
	Clients      string   `json:"clients,omitempty" enum:"none,wired,all" doc:"UniFi und FRITZ!Box: welche verbundenen Geräte, ohne Angabe wired"`
	Address      string   `json:"address,omitempty" maxLength:"64" doc:"Docker: IP des Hosts"`
	User         string   `json:"user,omitempty" maxLength:"200" doc:"FRITZ!Box: Benutzer, OPNsense: API-Schlüssel; das Geheimnis dazu steht in token"`
	DHCP         string   `json:"dhcp,omitempty" enum:"kea,dnsmasq" doc:"OPNsense: DHCP-Dienst, der die Namen der Geräte liefert"`
	Interval     int      `json:"interval" minimum:"0" doc:"Sekunden zwischen zwei Scans, 0: nur von Hand"`
}

type sourceInputBody struct {
	SourceFields
	Token *string `json:"token,omitempty" maxLength:"500" doc:"wird verschlüsselt gespeichert und nie ausgegeben; ohne Angabe bleibt das bisherige"`
}

type hintBody struct {
	Code  string `json:"code" enum:"no_guests,unreadable,agent_denied,guest_unreadable,uplink_unreadable,networks_denied,names_denied"`
	Count int    `json:"count"`
}

type sourceBody struct {
	ID string `json:"id"`
	SourceFields
	HasToken    bool       `json:"hasToken"`
	Running     bool       `json:"running"`
	Error       string     `json:"error" enum:",blocked,dns,timeout,refused,certificate,unreachable,unauthorized,denied,not_found,http_status,format,too_large,too_old,no_site,many_sites,secret"`
	Count       int        `json:"count" doc:"beim letzten Scan gefundene Objekte"`
	Hints       []hintBody `json:"hints" nullable:"false"`
	ScannedAt   *time.Time `json:"scannedAt,omitempty"`
	SucceededAt *time.Time `json:"succeededAt,omitempty"`
	NextAt      *time.Time `json:"nextAt,omitempty"`
}

type sourcesOutput struct {
	Body struct {
		Sources []sourceBody `json:"sources" nullable:"false"`
	}
}

type sourceOutput struct{ Body sourceBody }

type createSourceInput struct{ Body sourceInputBody }

type updateSourceInput struct {
	NodePath
	Body sourceInputBody
}

type trySourceInput struct {
	Body struct {
		SourceFields
		Token *string `json:"token,omitempty" maxLength:"500"`
		ID    string  `json:"id,omitempty" maxLength:"64" doc:"bestehende Quelle, deren Token benutzt werden soll"`
	}
}

type certificateBody struct {
	URL         string    `json:"url"`
	Fingerprint string    `json:"fingerprint"`
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	NotAfter    time.Time `json:"notAfter"`
}

type trySourceOutput struct {
	Body struct {
		Error        string            `json:"error" doc:"leer: gelungen; sonst wie error einer Quelle"`
		Version      string            `json:"version"`
		Count        int               `json:"count"`
		Hints        []hintBody        `json:"hints" nullable:"false"`
		Certificates []certificateBody `json:"certificates" nullable:"false" doc:"noch nicht bestätigte Zertifikate, nur bei error certificate"`
	}
}

type linkedEntry struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	TypeID string `json:"typeId"`
}

type originBody struct {
	SourceID     string     `json:"sourceId"`
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	Online       bool       `json:"online"`
	LastSeen     time.Time  `json:"lastSeen"`
	MissingSince *time.Time `json:"missingSince,omitempty"`
}

type proposalBody struct {
	Key        string       `json:"key"`
	Title      string       `json:"title"`
	TypeID     string       `json:"typeId"`
	DeviceType string       `json:"deviceType"`
	Vendor     string       `json:"vendor"`
	Detail     string       `json:"detail" doc:"Image, Modell oder Subnetz"`
	MACs       []string     `json:"macs" nullable:"false"`
	IPs        []string     `json:"ips" nullable:"false"`
	On         string       `json:"on" doc:"Name dessen, worauf es läuft"`
	Online     bool         `json:"online"`
	Ignored    bool         `json:"ignored"`
	FirstSeen  time.Time    `json:"firstSeen"`
	ParentID   string       `json:"parentId" doc:"vorgeschlagener Ordner, leer: oberste Ebene"`
	Match      *linkedEntry `json:"match,omitempty" doc:"bestehender Eintrag, der dazu passt"`
	Reason     string       `json:"reason" enum:",mac,vlan,ip,name" doc:"woran match erkannt wurde"`
	Origins    []originBody `json:"origins" nullable:"false"`
}

type deviationBody struct {
	Entry linkedEntry `json:"entry"`
	Key   string      `json:"key" doc:"Schlüssel des Feldes, ports oder nic: mit MAC"`
	Found string      `json:"found"`
}

type missingBody struct {
	Entry linkedEntry `json:"entry"`
	Name  string      `json:"name"`
	Since time.Time   `json:"since"`
}

type issueBody struct {
	Code    string        `json:"code" enum:"same_mac,same_ip,same_vlan,kind,two_entries,other_mac,other_host"`
	Value   string        `json:"value"`
	Items   []string      `json:"items" nullable:"false"`
	Entries []linkedEntry `json:"entries" nullable:"false"`
}

type inboxOutput struct {
	Body struct {
		Proposals  []proposalBody  `json:"proposals" nullable:"false"`
		Deviations []deviationBody `json:"deviations" nullable:"false"`
		Missing    []missingBody   `json:"missing" nullable:"false"`
		Issues     []issueBody     `json:"issues" nullable:"false"`
	}
}

type discoverySummaryOutput struct {
	Body struct {
		Sources int `json:"sources"`
		Failing int `json:"failing"`
		Open    int `json:"open" doc:"Vorschläge, über die noch niemand entschieden hat"`
		Issues  int `json:"issues"`
	}
}

type acceptInput struct {
	Body struct {
		Items []struct {
			Key        string `json:"key" maxLength:"1000"`
			EntryID    string `json:"entryId,omitempty" maxLength:"64" doc:"bestehender Eintrag; ohne Angabe entsteht ein neuer"`
			Title      string `json:"title,omitempty" maxLength:"1000"`
			TypeID     string `json:"typeId,omitempty" maxLength:"64"`
			DeviceType string `json:"deviceType,omitempty" maxLength:"64"`
			ParentID   string `json:"parentId,omitempty" maxLength:"64"`
		} `json:"items" nullable:"false" minItems:"1" maxItems:"1000"`
	}
}

type acceptOutput struct {
	Body struct {
		Results []acceptResult `json:"results" nullable:"false"`
	}
}

type acceptResult struct {
	Key     string `json:"key"`
	EntryID string `json:"entryId"`
	Error   string `json:"error" doc:"leer: übernommen"`
	Field   string `json:"field" doc:"Angabe, an der es lag"`
}

type ignoreInput struct {
	Body struct {
		Keys    []string `json:"keys" nullable:"false" minItems:"1" maxItems:"10000"`
		Ignored bool     `json:"ignored"`
	}
}

type entryDiscoveryOutput struct {
	Body struct {
		Origins      []originBody     `json:"origins" nullable:"false" doc:"leer: nicht erkannt"`
		Deviations   []foundValueBody `json:"deviations" nullable:"false"`
		MissingSince *time.Time       `json:"missingSince,omitempty"`
	}
}

type foundValueBody struct {
	Key   string `json:"key"`
	Found string `json:"found"`
}

type adoptInput struct {
	NodePath
	Body struct {
		Key string `json:"key" minLength:"1" maxLength:"100"`
	}
}

func moment(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

func toHints(list []discovery.Hint) []hintBody {
	out := make([]hintBody, len(list))
	for i, h := range list {
		out[i] = hintBody(h)
	}
	return out
}

func toSource(x discovery.Source) sourceBody {
	b := sourceBody{ID: x.ID, SourceFields: SourceFields{Name: x.Name, Kind: x.Kind, URLs: orEmpty(x.Config.URLs), Fingerprints: orEmpty(x.Config.Fingerprints),
		Site: x.Config.Site, Clients: x.Config.Clients, Address: x.Config.Address, User: x.Config.User, DHCP: x.Config.DHCP, Interval: x.Interval},
		HasToken: len(x.Secret) > 0, Running: x.Running, Error: x.Error, Count: x.Count, Hints: toHints(x.Hints), ScannedAt: moment(x.ScannedAt), SucceededAt: moment(x.SucceededAt)}
	if x.Interval > 0 {
		b.NextAt = moment(x.NextAt)
	}
	return b
}

func fromSource(id string, f SourceFields) discovery.Source {
	return discovery.Source{ID: id, Kind: f.Kind, Name: f.Name, Interval: f.Interval,
		Config: discovery.Config{URLs: f.URLs, Fingerprints: f.Fingerprints, Site: f.Site, Clients: f.Clients, Address: f.Address, User: f.User, DHCP: f.DHCP}}
}

func toRef(e discovery.Identity) linkedEntry { return linkedEntry{e.ID, e.Title, e.TypeID} }

func toOrigins(list []discovery.Origin) []originBody {
	out := make([]originBody, len(list))
	for i, o := range list {
		out[i] = originBody{o.SourceID, o.Name, o.Kind, o.Online, o.LastSeen, moment(o.MissingSince)}
	}
	return out
}

func toProposal(p discovery.Proposal) proposalBody {
	b := proposalBody{Key: p.Key, Title: p.Title, TypeID: p.TypeID, DeviceType: p.DeviceType, Vendor: p.Vendor, Detail: p.Detail, MACs: orEmpty(p.MACs), IPs: orEmpty(p.IPs),
		On: p.On, Online: p.Online, Ignored: p.Ignored, FirstSeen: p.FirstSeen, ParentID: p.ParentID, Reason: p.Reason, Origins: toOrigins(p.Origins)}
	if p.Match != nil {
		ref := toRef(*p.Match)
		b.Match = &ref
	}
	return b
}

func toResult(r discovery.Result) acceptResult {
	out := acceptResult{Key: r.Key, EntryID: r.EntryID}
	var bad problem.Validation
	switch {
	case r.Err == nil:
	case errors.As(r.Err, &bad) && len(bad) > 0:
		out.Error, out.Field = bad[0].Code, bad[0].Path
	case errors.Is(r.Err, problem.ErrNotFound):
		out.Error = "not_found"
	default:
		out.Error = "forbidden"
	}
	return out
}

func (s *Server) registerDiscovery() {
	tags := []string{"discovery"}

	personal(s, huma.Operation{OperationID: "list-sources", Method: http.MethodGet, Path: "/sources", Tags: tags, Summary: "Quellen der automatischen Erkennung"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*sourcesOutput, error) {
			list, err := s.discovery.Sources(ctx, v)
			out := &sourcesOutput{}
			out.Body.Sources = make([]sourceBody, len(list))
			for i, x := range list {
				out.Body.Sources[i] = toSource(x)
			}
			return out, err
		})
	save := func(ctx context.Context, v access.Viewer, id string, b sourceInputBody) (*sourceOutput, error) {
		x, err := s.discovery.SaveSource(ctx, v, fromSource(id, b.SourceFields), b.Token)
		return &sourceOutput{toSource(x)}, err
	}
	personal(s, huma.Operation{OperationID: "create-source", Method: http.MethodPost, Path: "/sources", Tags: tags, Summary: "Quelle anlegen", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, v access.Viewer, in *createSourceInput) (*sourceOutput, error) {
			return save(ctx, v, "", in.Body)
		})
	personal(s, huma.Operation{OperationID: "update-source", Method: http.MethodPut, Path: "/sources/{id}", Tags: tags, Summary: "Quelle ändern", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *updateSourceInput) (*sourceOutput, error) {
			return save(ctx, v, in.ID, in.Body)
		})
	personal(s, huma.Operation{OperationID: "delete-source", Method: http.MethodDelete, Path: "/sources/{id}", Tags: tags,
		Summary: "Quelle löschen, übernommene Einträge und Beziehungen bleiben", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.discovery.DeleteSource(ctx, v, in.ID)
		})
	personal(s, huma.Operation{OperationID: "try-source", Method: http.MethodPost, Path: "/sources/try", Tags: tags, Summary: "Verbindung testen, ohne zu speichern", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *trySourceInput) (*trySourceOutput, error) {
			t, err := s.discovery.Try(ctx, v, fromSource(in.Body.ID, in.Body.SourceFields), in.Body.Token)
			out := &trySourceOutput{}
			b := &out.Body
			b.Error, b.Version, b.Count, b.Hints = t.Error, t.Version, t.Count, toHints(t.Hints)
			b.Certificates = make([]certificateBody, len(t.Certificates))
			for i, c := range t.Certificates {
				b.Certificates[i] = certificateBody(c)
			}
			return out, err
		})
	personal(s, huma.Operation{OperationID: "scan-source", Method: http.MethodPost, Path: "/sources/{id}/scan", Tags: tags, Summary: "Jetzt scannen, im Hintergrund",
		DefaultStatus: http.StatusAccepted, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.discovery.Scan(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "list-discoveries", Method: http.MethodGet, Path: "/discoveries", Tags: tags, Summary: "Gefundenes, Abweichungen und Widersprüche", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*inboxOutput, error) {
			in, err := s.discovery.Inbox(ctx, v)
			out := &inboxOutput{}
			b := &out.Body
			b.Proposals, b.Deviations = make([]proposalBody, len(in.Proposals)), make([]deviationBody, len(in.Deviations))
			b.Missing, b.Issues = make([]missingBody, len(in.Missing)), make([]issueBody, len(in.Issues))
			for i, p := range in.Proposals {
				b.Proposals[i] = toProposal(p)
			}
			for i, d := range in.Deviations {
				b.Deviations[i] = deviationBody{toRef(d.Entry), d.Key, d.Found}
			}
			for i, m := range in.Missing {
				b.Missing[i] = missingBody{toRef(m.Entry), m.Name, m.Since}
			}
			for i, x := range in.Issues {
				b.Issues[i] = issueBody{x.Code, x.Value, orEmpty(x.Items), make([]linkedEntry, len(x.Entries))}
				for k, id := range x.Entries {
					b.Issues[i].Entries[k] = toRef(in.Entries[id])
				}
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "count-discoveries", Method: http.MethodGet, Path: "/discoveries/summary", Tags: tags, Summary: "Zahlen zur Erkennung", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*discoverySummaryOutput, error) {
			sum, err := s.discovery.Summary(ctx, v)
			out := &discoverySummaryOutput{}
			out.Body.Sources, out.Body.Failing, out.Body.Open, out.Body.Issues = sum.Sources, sum.Failing, sum.Open, sum.Issues
			return out, err
		})
	secured(s, huma.Operation{OperationID: "accept-discoveries", Method: http.MethodPost, Path: "/discoveries/accept", Tags: tags,
		Summary: "Gefundenes als Einträge anlegen oder bestehenden zuordnen", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *acceptInput) (*acceptOutput, error) {
			choices := make([]discovery.Choice, len(in.Body.Items))
			for i, x := range in.Body.Items {
				choices[i] = discovery.Choice(x)
			}
			list, err := s.discovery.Accept(ctx, v, choices)
			out := &acceptOutput{}
			out.Body.Results = make([]acceptResult, len(list))
			for i, r := range list {
				out.Body.Results[i] = toResult(r)
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "ignore-discoveries", Method: http.MethodPost, Path: "/discoveries/ignore", Tags: tags,
		Summary: "Gefundenes ausblenden oder zurückholen", DefaultStatus: http.StatusNoContent, Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *ignoreInput) (*struct{}, error) {
			return nil, s.discovery.Ignore(ctx, v, in.Body.Keys, in.Body.Ignored)
		})

	secured(s, huma.Operation{OperationID: "get-entry-discovery", Method: http.MethodGet, Path: "/entries/{id}/discovery", Tags: tags, Summary: "Was die Erkennung zu einem Eintrag weiß", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*entryDiscoveryOutput, error) {
			st, err := s.discovery.Status(ctx, v, in.ID)
			out := &entryDiscoveryOutput{}
			out.Body.Origins, out.Body.MissingSince = toOrigins(st.Origins), moment(st.MissingSince)
			out.Body.Deviations = make([]foundValueBody, len(st.Deviations))
			for i, d := range st.Deviations {
				out.Body.Deviations[i] = foundValueBody{d.Key, d.Found}
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "adopt-discovery", Method: http.MethodPost, Path: "/entries/{id}/discovery/adopt", Tags: tags,
		Summary: "Abweichende Angabe übernehmen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *adoptInput) (*struct{}, error) {
			return nil, s.discovery.Adopt(ctx, v, in.ID, in.Body.Key)
		})
	secured(s, huma.Operation{OperationID: "release-discovery", Method: http.MethodDelete, Path: "/entries/{id}/discovery", Tags: tags,
		Summary: "Eintrag von allen Quellen lösen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.discovery.Release(ctx, v, in.ID)
		})
}
