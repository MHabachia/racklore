package discovery

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"racklore/internal/network"
	"racklore/internal/outbound"
)

const (
	requestTimeout = 15 * time.Second
	maxAnswer      = 20 << 20
	parallel       = 4
)

// conn liest eine Quelle. Außer GET gibt es nur den einen Aufruf, mit dem die FRITZ!Box den Ort ihrer Geräteliste nennt.
type conn struct {
	client *http.Client
	base   string
	header http.Header
	login  login // nur FRITZ!Box
}

func newConn(g *outbound.Guard, c Config) *conn {
	client := g.Client(requestTimeout)
	if len(c.Fingerprints) > 0 {
		client = g.Pinned(requestTimeout, c.Fingerprints)
	}
	base := ""
	if len(c.URLs) > 0 {
		base = c.URLs[0]
	}
	return &conn{client: client, base: base, header: http.Header{"User-Agent": {"Racklore"}, "Accept": {"application/json, text/xml"}}}
}

// status ist eine Antwort außer 200. Der Inhalt bleibt draußen, er kann Geheimes enthalten.
type status struct {
	code int
	path string
}

func (s status) Error() string { return fmt.Sprintf("%s: status %d", s.path, s.code) }

func (s status) Unwrap() error {
	switch s.code {
	case http.StatusUnauthorized:
		return errUnauthorized
	case http.StatusForbidden:
		return errDenied
	case http.StatusNotFound:
		return errNotFound
	}
	return errStatus
}

type answer struct {
	code   int
	header http.Header
	body   []byte
}

func (c *conn) send(ctx context.Context, method, path, body string, header http.Header) (out answer, err error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, strings.NewReader(body))
	if err != nil {
		return out, err
	}
	maps.Copy(req.Header, c.header)
	maps.Copy(req.Header, header)
	res, err := c.client.Do(req)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return out, err
	}
	if len(raw) > maxAnswer {
		return out, errTooLarge
	}
	return answer{res.StatusCode, res.Header, raw}, nil
}

func (c *conn) fetch(ctx context.Context, path string, into any, parse func([]byte, any) error) error {
	res, err := c.send(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return err
	}
	where, _, _ := strings.Cut(path, "?") // dahinter kann eine Sitzung stehen
	if res.code != http.StatusOK {
		return status{res.code, where}
	}
	// Meldungen der Parser können Teile der Antwort zitieren.
	if parse(res.body, into) != nil {
		return fmt.Errorf("%s: %w", where, errFormat)
	}
	return nil
}

func (c *conn) get(ctx context.Context, path string, into any) error {
	return c.fetch(ctx, path, into, json.Unmarshal)
}

func (c *conn) getXML(ctx context.Context, path string, into any) error {
	return c.fetch(ctx, path, into, xml.Unmarshal)
}

// decode liest eine Liste und zählt Einträge, die nicht passen. Passt keiner, ist die ganze Antwort unbrauchbar:
// Sie als leer zu werten sähe aus, als wäre alles verschwunden.
func decode[T any](list []json.RawMessage, valid func(T) bool) (out []T, skipped int, err error) {
	for _, raw := range list {
		var x T
		if json.Unmarshal(raw, &x) != nil || !valid(x) {
			skipped++
			continue
		}
		out = append(out, x)
	}
	if len(list) > 0 && len(out) == 0 {
		return nil, skipped, errFormat
	}
	return out, skipped, nil
}

// each führt fn für alle Stellen aus, höchstens parallel gleichzeitig.
func each(count int, fn func(int)) {
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i := range count {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			fn(i)
		})
	}
	wg.Wait()
}

// usableIP nimmt IPv4-Adressen mit oder ohne Präfixlänge. IPv6 bleibt weg: Die Adressen wechseln oft täglich
// und würden den Verlauf der Einträge füllen.
func usableIP(raw string) (netip.Addr, bool) {
	raw, _, _ = strings.Cut(strings.TrimSpace(raw), "/")
	ip, err := network.ParseIP(raw)
	ok := err == nil && ip.Is4() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified() && !ip.IsMulticast()
	return ip, ok
}

// tidy begrenzt fremde Texte und bringt Adressen in die gespeicherte Form.
func tidy(o *Object) {
	o.Name = clean(o.Name)
	for key, value := range o.Fields {
		if o.Fields[key] = clean(value); o.Fields[key] == "" {
			delete(o.Fields, key)
		}
	}
	for i := range o.NICs {
		if name := []rune(clean(o.NICs[i].Name)); len(name) > 64 {
			o.NICs[i].Name = string(name[:64])
		} else {
			o.NICs[i].Name = string(name)
		}
		o.NICs[i].Addresses = o.NICs[i].Addresses[:min(len(o.NICs[i].Addresses), 32)]
	}
	o.NICs = o.NICs[:min(len(o.NICs), 32)]
	o.Ports = o.Ports[:min(len(o.Ports), 256)]
	for i := range o.Links {
		o.Links[i].Note = clean(o.Links[i].Note)
	}
}
