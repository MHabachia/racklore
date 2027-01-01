package transfer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"racklore/internal/access"
	"racklore/internal/node"
	"racklore/internal/relation"
)

const stack = `
name: media
services:
  web:
    image: nginx:${TAG}
    container_name: proxy
    ports: ["443:8443", "127.0.0.1:8080:80/tcp", "53:53/udp"]
    networks:
      front: {ipv4_address: 172.30.0.10}
      edge:
    volumes:
      - certs:/certs:ro
      - ./conf:/etc/nginx
    environment:
      DB_PASSWORD: streng-geheim-123
      TZ: ${TZ:-Europe/Berlin}
    depends_on: [db]
  db:
    image: postgres:17
    env_file: /etc/passwd
    volumes: [data:/var/lib/postgresql]
  sidecar:
    image: busybox
    network_mode: service:web
    profiles: [debug]
networks:
  front:
    ipam: {config: [{subnet: 172.30.0.0/24, gateway: 172.30.0.1}]}
  edge: {external: true}
volumes:
  certs:
  data: {name: pgdata}
`

func TestCompose(t *testing.T) {
	f := setup(t)
	host, err := f.s.nodes.CreateEntry(t.Context(), f.admin, "", "host", node.Content{Title: "pve"})
	if err != nil {
		t.Fatal(err)
	}
	edge, err := f.s.nodes.CreateEntry(t.Context(), f.admin, "", "network", node.Content{Title: "edge"})
	if err != nil {
		t.Fatal(err)
	}
	in := Compose{Content: stack, HostID: host.ID, Locale: "de"}
	sum, _, err := f.s.Compose(t.Context(), f.admin, in, true)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Title != "media" || sum.Entries != 6 || len(sum.Plan) != 6 {
		t.Fatalf("%+v", sum)
	}
	for _, w := range []Warning{{"variable_missing", "TAG"}, {"reference_skipped", "db: env_file"}} {
		if !slices.Contains(sum.Warnings, w) {
			t.Errorf("Hinweis %v fehlt: %v", w, sum.Warnings)
		}
	}
	if slices.Contains(sum.Warnings, Warning{"variable_missing", "TZ"}) {
		t.Error("TZ hat eine Vorgabe")
	}

	if _, _, err := f.s.Compose(t.Context(), f.admin, in, false); err != nil {
		t.Fatal(err)
	}
	if j := f.wait(); j.State != "done" {
		t.Fatalf("%+v", j)
	}
	byTitle := map[string]node.Entry{}
	tree, err := f.s.nodes.Tree(t.Context(), f.admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range tree {
		if n.Kind == node.KindEntry {
			if byTitle[n.Title], err = f.s.nodes.Entry(t.Context(), f.admin, n.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	web := byTitle["proxy"]
	if web.Fields["image"] != "nginx:${TAG}" || len(web.Ports) != 3 || web.Ports[0].HostPort != 443 || web.Ports[1].BindIP != "127.0.0.1" || web.Ports[2].Proto != "udp" {
		t.Errorf("%+v", web)
	}
	if len(web.Interfaces) != 1 || web.Interfaces[0].Addresses[0] != "172.30.0.10" {
		t.Errorf("%+v", web.Interfaces)
	}
	if !strings.Contains(web.Body, "`DB_PASSWORD`") || !strings.Contains(web.Body, "./conf") {
		t.Errorf("Beschreibung: %s", web.Body)
	}
	for title, e := range byTitle {
		if strings.Contains(e.Body, "streng-geheim") {
			t.Errorf("%s enthält den Wert einer Umgebungsvariablen", title)
		}
	}
	if byTitle["media_front"].Fields["cidr"] != "172.30.0.0/24" {
		t.Errorf("%+v", byTitle["media_front"])
	}

	g, err := relation.NewService(f.db).Graph(t.Context(), f.admin, "", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	title := map[string]string{}
	for _, n := range g.Nodes {
		title[n.ID] = n.Title
	}
	got := []string{}
	for _, r := range g.Relations {
		a, b := title[r.SourceID], title[r.TargetID]
		if r.Type == relation.ConnectedTo && a > b {
			a, b = b, a
		}
		got = append(got, a+" "+string(r.Type)+" "+b)
	}
	slices.Sort(got)
	want := []string{"db depends_on pgdata", "db runs_on pve", "edge connected_to proxy", "media_front connected_to proxy", "proxy depends_on db",
		"proxy depends_on media_certs", "proxy runs_on pve", "sidecar depends_on proxy", "sidecar runs_on pve"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("Beziehungen\n%v\nerwartet\n%v", got, want)
	}
	if byTitle["edge"].ID != edge.ID {
		t.Error("das vorhandene Netz wurde nicht wiederverwendet")
	}
}

// Die Datei darf nichts vom Server preisgeben, weder Dateien noch Umgebungsvariablen.
func TestComposeReadsNothingElse(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "other.yaml")
	if err := os.WriteFile(secret, []byte("services:\n  leaked:\n    image: leaked\n    environment: {LEAK: geheim}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SERVER_ONLY", "geheim")
	for name, text := range map[string]string{
		"include":  "include: [" + secret + "]\nservices: {a: {image: x}}",
		"extends":  "services: {a: {image: x, extends: {file: " + secret + ", service: leaked}}}",
		"env_file": "services: {a: {image: x, env_file: [" + secret + "]}}",
		"label":    "services: {a: {image: x, label_file: [" + secret + "]}}",
		"variable": "services: {a: {image: 'x${SERVER_ONLY}', environment: [SERVER_ONLY]}}",
	} {
		b, _, err := readCompose(t.Context(), Compose{Content: text}, nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, d := range b.docs {
			if all := d.content.Title + d.content.Body + d.content.Fields["image"]; strings.Contains(all, "leaked") || strings.Contains(all, "geheim") || strings.Contains(all, "LEAK") {
				t.Errorf("%s gibt Serverdaten preis: %s", name, all)
			}
		}
	}
}

func TestComposeRejects(t *testing.T) {
	f := setup(t)
	bomb := "a: &a [x,x,x,x,x,x,x,x,x]\n"
	for i, prev := 'b', 'a'; i <= 'i'; i, prev = i+1, i {
		bomb += string(i) + ": &" + string(i) + " [" + strings.Repeat("*"+string(prev)+",", 8) + "*" + string(prev) + "]\n"
	}
	for name, text := range map[string]string{"leer": "", "kein yaml": "{{{", "anderes": "foo: bar", "bombe": bomb, "groß": strings.Repeat("#", maxCompose+1)} {
		if _, _, err := f.s.Compose(t.Context(), f.admin, Compose{Content: text}, true); err == nil {
			t.Errorf("%s wurde angenommen", name)
		} else if _, ok := err.(SourceError); !ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := f.s.Compose(t.Context(), access.Viewer{}, Compose{Content: stack}, false); err == nil {
		t.Error("ohne Rechte angenommen")
	}
}
