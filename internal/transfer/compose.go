package transfer

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/template"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/sirupsen/logrus"

	"racklore/internal/access"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/relation"
)

const maxCompose = 1 << 20

func init() {
	// compose-go meldet Nebensächliches über ein eigenes Protokoll. Was zählt, steht in den Hinweisen des Imports.
	logrus.SetOutput(io.Discard)
}

type Compose struct {
	Content  string `json:"content" doc:"Inhalt der docker-compose.yml"`
	ParentID string `json:"parentId" maxLength:"64"`
	Title    string `json:"title" maxLength:"200" doc:"leer = Name des Projekts"`
	HostID   string `json:"hostId" maxLength:"64" doc:"Eintrag, auf dem die Container laufen; leer = keiner"`
	Locale   string `json:"locale" enum:"de,en" doc:"Sprache der angelegten Texte"`
}

// link wird zu einer Beziehung, sobald beide Einträge angelegt sind. Steht target fest, ist es ein bestehender Eintrag.
type link struct {
	from   *doc
	to     *doc
	target string
	kind   relation.Type
	note   string
}

// Compose legt aus einer Compose-Datei Einträge und Beziehungen an. Mit dryRun entsteht nur die Übersicht.
func (s *Service) Compose(ctx context.Context, v access.Viewer, c Compose, dryRun bool) (sum Summary, j Job, err error) {
	known, err := s.nodes.Tree(ctx, v)
	if err != nil {
		return sum, j, err
	}
	b, name, err := readCompose(ctx, c, known)
	if err != nil {
		return sum, j, err
	}
	if c.HostID != "" {
		if _, err := s.nodes.Entry(ctx, v, c.HostID); err != nil {
			return sum, j, err
		}
	}
	if dryRun {
		sum = b.summary()
		sum.Title = name
		return sum, j, nil
	}
	if strings.TrimSpace(c.Title) == "" {
		c.Title = name
	}
	j, err = s.start(ctx, v, c.ParentID, c.Title, func(context.Context) (*batch, error) { return b, nil }, func() {})
	return sum, j, err
}

// loadCompose liest nur den übergebenen Text. include, extends, env_file und label_file könnten auf Dateien dieses
// Servers zeigen, und Variablen auf seine Umgebung. Beides bleibt deshalb abgeschaltet.
func loadCompose(ctx context.Context, text string, keepVariables bool, missing map[string]bool) (p *types.Project, model map[string]any, err error) {
	defer func() {
		// Die Bibliothek verarbeitet fremde Eingaben. Ein Absturz dort darf den Server nicht mitreißen.
		if r := recover(); r != nil {
			p, model, err = nil, nil, fmt.Errorf("compose-datei: %v", r)
		}
	}()
	details := types.ConfigDetails{WorkingDir: "/", ConfigFiles: []types.ConfigFile{{Filename: "compose.yaml", Content: []byte(text)}}, Environment: types.Mapping{}}
	opts := loader.ToOptions(&details, []func(*loader.Options){func(o *loader.Options) {
		o.SkipInclude, o.SkipExtends, o.SkipResolveEnvironment, o.SkipResolveLabels = true, true, true, true
		o.SkipNormalization, o.ResolvePaths = true, false
		o.Profiles = []string{"*"}
		o.SetProjectName("compose", true)
		o.Interpolate.Substitute = func(value string, _ template.Mapping) (string, error) {
			open := map[string]bool{}
			for name, x := range template.ExtractVariables(map[string]any{"x": value}, template.DefaultPattern) {
				if x.DefaultValue == "" && x.PresenceValue == "" {
					open[name], missing[name] = true, true
				}
			}
			return template.Substitute(value, func(name string) (string, bool) {
				if open[name] {
					if keepVariables {
						return "${" + name + "}", true
					}
					return "", true
				}
				return "", false
			})
		}
	}})
	if model, err = loader.LoadModelWithContext(ctx, details, func(o *loader.Options) { *o = *opts }); err != nil {
		return nil, nil, err
	}
	p, err = loader.ModelToProject(model, opts, details)
	return p, model, err
}

func projectTitle(text string) string {
	for line := range strings.Lines(text) {
		if value, ok := strings.CutPrefix(line, "name:"); ok {
			value, _, _ = strings.Cut(value, " #")
			if value = strings.Trim(strings.TrimSpace(value), `"'`); value != "" {
				return value
			}
		}
	}
	return ""
}

func readCompose(ctx context.Context, c Compose, known []node.Node) (*batch, string, error) {
	if len(c.Content) > maxCompose {
		return nil, "", SourceError{"too_large"}
	}
	missing := map[string]bool{}
	p, model, err := loadCompose(ctx, c.Content, true, missing)
	if err != nil {
		// Eine Variable kann an einer Stelle stehen, die eine Zahl verlangt.
		if p, model, err = loadCompose(ctx, c.Content, false, missing); err != nil {
			return nil, "", SourceError{"not_compose"}
		}
	}
	services := p.AllServices()
	if len(services) == 0 {
		return nil, "", SourceError{"not_compose"}
	}
	project := projectTitle(c.Content)

	b := &batch{close: func() {}, resolve: noReferences, planned: true}
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		b.add("variable_missing", name)
	}
	if model["include"] != nil {
		b.add("reference_skipped", "include")
	}
	words := texts[c.Locale]
	if words == nil {
		words = texts["en"]
	}
	existing := func(typeID, title string) string {
		id := ""
		for _, n := range known {
			if n.TypeID == typeID && strings.EqualFold(n.Title, title) {
				if id != "" {
					return "" // nicht eindeutig
				}
				id = n.ID
			}
		}
		return id
	}
	add := func(typeID, title, where, detail string) *doc {
		d := &doc{typeID: typeID, where: where, detail: detail, content: node.Content{Title: title, Fields: map[string]string{}}}
		b.docs = append(b.docs, d)
		return d
	}
	// goal ist ein geplanter oder ein bestehender Eintrag für ein Netz oder Volume.
	type goal struct {
		doc *doc
		id  string
	}
	realName := func(key, name string) string {
		// Ohne eigenen Namen setzt Docker den Projektnamen davor.
		if name != "" {
			return name
		}
		if project != "" {
			return project + "_" + key
		}
		return key
	}

	networks, volumes := map[string]goal{}, map[string]goal{}
	for _, key := range slices.Sorted(maps.Keys(p.Networks)) {
		n := p.Networks[key]
		title := realName(key, n.Name)
		if n.External {
			if title = n.Name; title == "" {
				title = key
			}
			if id := existing("network", title); id != "" {
				networks[key] = goal{id: id}
				continue
			}
		}
		d := add("network", title, title, "")
		for _, pool := range n.Ipam.Config {
			if pool != nil && pool.Subnet != "" {
				d.content.Fields["cidr"], d.detail = pool.Subnet, pool.Subnet
				if pool.Gateway != "" {
					d.content.Fields["gateway"] = pool.Gateway
				}
				break
			}
		}
		if n.Driver != "" {
			d.content.Body = words["driver"] + ": " + code(n.Driver) + "\n"
		}
		networks[key] = goal{doc: d}
	}
	for _, key := range slices.Sorted(maps.Keys(p.Volumes)) {
		x := p.Volumes[key]
		title := realName(key, x.Name)
		if x.External {
			if title = x.Name; title == "" {
				title = key
			}
			if id := existing("storage", title); id != "" {
				volumes[key] = goal{id: id}
				continue
			}
		}
		d := add("storage", title, title, "")
		if device := x.DriverOpts["device"]; device != "" && x.DriverOpts["type"] != "tmpfs" {
			d.content.Fields["path"], d.detail = device, device
		}
		if x.Driver != "" {
			d.content.Body = words["driver"] + ": " + code(x.Driver) + "\n"
		}
		volumes[key] = goal{doc: d}
	}

	containers := map[string]*doc{}
	for _, name := range slices.Sorted(maps.Keys(services)) {
		x := services[name]
		title := x.ContainerName
		if title == "" {
			title = name
		}
		d := add("container", title, title, x.Image)
		containers[name] = d
		if x.Image != "" {
			d.content.Fields["image"] = x.Image
		}
		d.content.Ports = b.ports(title, x.Ports)
		d.content.Body = describe(x, words)
		if x.Extends != nil {
			b.add("reference_skipped", title+": extends")
		}
		if len(x.EnvFiles) > 0 {
			b.add("reference_skipped", title+": env_file")
		}
		if c.HostID != "" {
			b.links = append(b.links, link{from: d, target: c.HostID, kind: relation.RunsOn})
		}
		for _, key := range slices.Sorted(maps.Keys(x.Networks)) {
			g, ok := networks[key]
			if !ok {
				continue // das Standardnetz, das Docker von selbst anlegt
			}
			if at := x.Networks[key]; at != nil {
				nic := network.Interface{Name: key, MAC: at.MacAddress, Addresses: []string{}}
				for _, ip := range []string{at.Ipv4Address, at.Ipv6Address} {
					if ip != "" {
						nic.Addresses = append(nic.Addresses, ip)
					}
				}
				if len(nic.Addresses) > 0 || nic.MAC != "" {
					d.content.Interfaces = append(d.content.Interfaces, nic)
				}
			}
			b.links = append(b.links, link{from: d, to: g.doc, target: g.id, kind: relation.ConnectedTo})
		}
		mounts := map[string][]string{}
		for _, m := range x.Volumes {
			if m.Type == types.VolumeTypeVolume && m.Source != "" {
				mounts[m.Source] = append(mounts[m.Source], m.Target)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(mounts)) {
			if g, ok := volumes[key]; ok {
				b.links = append(b.links, link{from: d, to: g.doc, target: g.id, kind: relation.DependsOn, note: strings.Join(mounts[key], ", ")})
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(services)) {
		x := services[name]
		needs := slices.Collect(maps.Keys(x.DependsOn))
		for _, mode := range []string{x.NetworkMode, x.Pid, x.Ipc} {
			if other, ok := strings.CutPrefix(mode, "service:"); ok {
				needs = append(needs, other)
			}
		}
		slices.Sort(needs)
		for _, other := range slices.Compact(needs) {
			if to := containers[other]; to != nil && other != name {
				b.links = append(b.links, link{from: containers[name], to: to, kind: relation.DependsOn})
			}
		}
	}
	if project == "" {
		project = "Compose"
	}
	return b, project, nil
}

func (b *batch) ports(where string, list []types.ServicePortConfig) []network.Port {
	out := []network.Port{}
	for _, p := range list {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		from, to, ranged := strings.Cut(p.Published, "-")
		published := 0
		var err error
		if p.Published != "" {
			published, err = strconv.Atoi(from)
		}
		if err != nil || ranged && from != to || proto != "tcp" && proto != "udp" || p.Target < 1 || p.Target > 65535 || published > 65535 {
			b.add("port_skipped", fmt.Sprintf("%s: %s:%d/%s", where, p.Published, p.Target, proto))
			continue
		}
		out = append(out, network.Port{BindIP: p.HostIP, HostPort: published, TargetPort: int(p.Target), Proto: proto})
	}
	return out
}

var texts = map[string]map[string]string{
	"de": {"driver": "Treiber", "build": "Eigenes Image aus", "restart": "Neustart", "network_mode": "Netzwerkmodus", "privileged": "Läuft privilegiert, also mit weitreichendem Zugriff auf den Host.",
		"mounts": "Eingebundene Pfade", "host": "Auf dem Host", "container": "Im Container", "ro": "nur lesen",
		"env": "Umgebungsvariablen", "env_note": "Nur die Namen. Werte gehören in den Passwortmanager, nicht ins Wiki."},
	"en": {"driver": "Driver", "build": "Image built from", "restart": "Restart", "network_mode": "Network mode", "privileged": "Runs privileged, with far-reaching access to the host.",
		"mounts": "Mounted paths", "host": "On the host", "container": "In the container", "ro": "read-only",
		"env": "Environment variables", "env_note": "Names only. Values belong in the password manager, not in the wiki."},
}

// describe hält fest, wofür es keine Felder gibt. Werte von Umgebungsvariablen und Befehlszeilen fehlen, weil dort
// häufig Passwörter stehen.
func describe(x types.ServiceConfig, words map[string]string) string {
	var out strings.Builder
	fact := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&out, "- %s: %s\n", name, code(value))
		}
	}
	if x.Build != nil {
		fact(words["build"], x.Build.Context)
	}
	fact(words["restart"], x.Restart)
	fact(words["network_mode"], x.NetworkMode)
	if x.Privileged {
		out.WriteString("- " + words["privileged"] + "\n")
	}
	binds := slices.DeleteFunc(slices.Clone(x.Volumes), func(m types.ServiceVolumeConfig) bool { return m.Type != types.VolumeTypeBind })
	if len(binds) > 0 {
		fmt.Fprintf(&out, "\n## %s\n\n| %s | %s |\n| --- | --- |\n", words["mounts"], words["host"], words["container"])
		for _, m := range binds {
			ro := ""
			if m.ReadOnly {
				ro = " (" + words["ro"] + ")"
			}
			fmt.Fprintf(&out, "| %s | %s%s |\n", code(m.Source), code(m.Target), ro)
		}
	}
	if len(x.Environment) > 0 {
		fmt.Fprintf(&out, "\n## %s\n\n%s\n\n", words["env"], words["env_note"])
		for _, name := range slices.Sorted(maps.Keys(x.Environment)) {
			fmt.Fprintf(&out, "- %s\n", code(name))
		}
	}
	return strings.TrimLeft(out.String(), "\n")
}

// code setzt fremden Text so in Markdown, dass er nichts bewirkt.
func code(s string) string {
	s = strings.Join(strings.Fields(strings.NewReplacer("`", "'", "|", "/").Replace(s)), " ")
	return "`" + s + "`"
}
