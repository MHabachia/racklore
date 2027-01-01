package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"racklore/internal/network"
	"racklore/internal/relation"
)

// dockerLabels sind die einzigen Labels, die gelesen werden. In fremden stehen mitunter Passwörter, ebenso in
// Befehlszeilen, die deshalb gar nicht erst im Typ vorkommen.
type dockerLabels struct {
	Project   string `json:"com.docker.compose.project"`
	Service   string `json:"com.docker.compose.service"`
	Number    string `json:"com.docker.compose.container-number"`
	DependsOn string `json:"com.docker.compose.depends_on"`
	OneOff    string `json:"com.docker.compose.oneoff"`
}

type dockerContainer struct {
	Names   []string
	Image   string
	State   string
	Created float64
	Labels  dockerLabels
	Ports   []struct {
		IP          string
		PrivatePort int
		PublicPort  int
		Type        string
	}
	Mounts []struct {
		Type        string
		Name        string
		Destination string
	}
	NetworkSettings struct {
		Networks map[string]struct{}
	}
}

// name: Alte Verknüpfungen ergänzen Namen wie "/andere/alias", der eigene hat nur einen Schrägstrich.
func (c dockerContainer) name() string {
	for _, n := range c.Names {
		if strings.LastIndex(n, "/") <= 0 {
			return strings.TrimPrefix(n, "/")
		}
	}
	return strings.TrimPrefix(c.Names[0], "/")
}

// ref: Die Container-ID taugt nicht als Bezug, sie wechselt mit jedem Update.
func (c dockerContainer) ref() string {
	if c.Labels.Project == "" || c.Labels.Service == "" {
		return "name:" + c.name()
	}
	return "compose:" + c.Labels.Project + "/" + c.Labels.Service + "/" + cmp.Or(c.Labels.Number, "1")
}

type dockerNetwork struct {
	Name   string
	Driver string
}

var (
	// Diese gibt es auf jedem Docker-Host, sie sagen nichts aus.
	defaultNetworks = []string{"bridge", "host", "none"}
	anonymousVolume = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func readDocker(ctx context.Context, c *conn, cfg Config) (*snapshot, error) {
	var version struct{ Version string }
	if err := c.get(ctx, "/version", &version); err != nil && !answered(err) {
		return nil, err // ohne Freigabe für die Version geht es weiter, ohne Verbindung nicht
	}
	var list, nets []json.RawMessage
	if err := c.get(ctx, "/containers/json?all=true", &list); err != nil {
		return nil, err
	}
	if err := c.get(ctx, "/networks", &nets); err != nil {
		return nil, err
	}
	containers, unreadable, err := decode(list, func(c dockerContainer) bool { return len(c.Names) > 0 && c.Names[0] != "" })
	if err != nil {
		return nil, err
	}
	networks, skipped, err := decode(nets, func(n dockerNetwork) bool { return n.Name != "" })
	if err != nil {
		return nil, err
	}

	snap := &snapshot{version: clean(version.Version)}
	snap.hint("unreadable", unreadable+skipped)
	snap.objects = append(snap.objects, Object{Ref: "engine", Kind: "host", Name: "Docker " + cfg.Address, Online: true, Loose: true,
		NICs: []network.Interface{{Addresses: []string{cfg.Address}}}})
	real := map[string]bool{}
	for _, n := range networks {
		if !slices.Contains(defaultNetworks, n.Name) && n.Driver != "host" && n.Driver != "null" {
			real[n.Name] = true
			snap.objects = append(snap.objects, Object{Ref: "network:" + n.Name, Kind: "network", Name: n.Name, Online: true})
		}
	}

	// Beim Ersetzen eines Containers gibt es kurz zwei, der neuere zählt. Einmalige Läufe zählen nie.
	current := map[string]dockerContainer{}
	for _, x := range containers {
		if known, ok := current[x.ref()]; !strings.EqualFold(x.Labels.OneOff, "true") && (!ok || x.Created > known.Created) {
			current[x.ref()] = x
		}
	}
	volumes := map[string]bool{}
	for _, ref := range slices.Sorted(maps.Keys(current)) {
		x := current[ref]
		o := Object{Ref: ref, Kind: "container", Name: x.name(), Online: x.State == "running", Fields: map[string]string{"image": image(x.Image)},
			Ports: dockerPorts(x), Links: []Link{{Type: relation.RunsOn, Ref: "engine"}}}
		for _, name := range slices.Sorted(maps.Keys(x.NetworkSettings.Networks)) {
			if real[name] {
				o.Links = append(o.Links, Link{Type: relation.ConnectedTo, Ref: "network:" + name})
			}
		}
		mounts := map[string][]string{}
		for _, m := range x.Mounts {
			if m.Type == "volume" && m.Name != "" && !anonymousVolume.MatchString(m.Name) {
				mounts[m.Name] = append(mounts[m.Name], m.Destination)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(mounts)) {
			volumes[name] = true
			slices.Sort(mounts[name])
			o.Links = append(o.Links, Link{Type: relation.DependsOn, Ref: "volume:" + name, Note: strings.Join(mounts[name], ", ")})
		}
		for _, other := range dependencies(ref, x, current) {
			o.Links = append(o.Links, Link{Type: relation.DependsOn, Ref: other})
		}
		snap.objects = append(snap.objects, o)
	}
	for _, name := range slices.Sorted(maps.Keys(volumes)) {
		snap.objects = append(snap.objects, Object{Ref: "volume:" + name, Kind: "storage", Name: name, Online: true})
	}
	return snap, nil
}

func answered(err error) bool { _, ok := err.(status); return ok }

// image: Ein Container, dessen Image inzwischen ersetzt wurde, nennt nur noch dessen Prüfsumme.
func image(s string) string {
	if strings.HasPrefix(s, "sha256:") {
		return ""
	}
	return s
}

func dockerPorts(c dockerContainer) []network.Port {
	out := []network.Port{}
	for _, p := range c.Ports {
		if p.Type != "tcp" && p.Type != "udp" || p.PrivatePort < 1 || p.PrivatePort > 65535 || p.PublicPort < 0 || p.PublicPort > 65535 {
			continue
		}
		port := network.Port{HostPort: p.PublicPort, TargetPort: p.PrivatePort, Proto: p.Type}
		// 0.0.0.0 und :: stehen getrennt in der Liste, gemeint ist einmal "alle Adressen".
		if ip, err := netip.ParseAddr(p.IP); err == nil && !ip.IsUnspecified() {
			port.BindIP = ip.String()
		}
		if !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	sortPorts(out)
	return out
}

func sortPorts(list []network.Port) {
	slices.SortFunc(list, func(a, b network.Port) int {
		return cmp.Or(cmp.Compare(a.TargetPort, b.TargetPort), cmp.Compare(a.Proto, b.Proto), cmp.Compare(a.HostPort, b.HostPort), cmp.Compare(a.BindIP, b.BindIP))
	})
}

// dependencies liest Angaben wie "db:service_healthy:false,cache:service_started:true".
func dependencies(ref string, c dockerContainer, all map[string]dockerContainer) []string {
	out := []string{}
	if c.Labels.Project == "" {
		return out
	}
	for part := range strings.SplitSeq(c.Labels.DependsOn, ",") {
		service, _, _ := strings.Cut(part, ":")
		for _, other := range slices.Sorted(maps.Keys(all)) {
			if l := all[other].Labels; service != "" && other != ref && l.Project == c.Labels.Project && l.Service == service && !slices.Contains(out, other) {
				out = append(out, other)
			}
		}
	}
	return out
}
