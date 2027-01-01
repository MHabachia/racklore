package node_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/access"
	"racklore/internal/blob"
	"racklore/internal/file"
	"racklore/internal/network"
	"racklore/internal/node"
	"racklore/internal/search"
)

// TestSearchSpeed misst das Ziel "unter 100 ms bei 10.000 Einträgen", zusätzlich mit 1.000 Dateien.
// Der Aufbau dauert etwas, deshalb nur mit RACKLORE_SCALE=1.
func TestSearchSpeed(t *testing.T) {
	if os.Getenv("RACKLORE_SCALE") == "" {
		t.Skip("nur mit RACKLORE_SCALE=1")
	}
	e := setup(t)
	words := []string{"Backup", "Netzteil", "Lüfter", "Container", "Proxmox", "Firewall", "Speicher", "Zertifikat", "Update", "Switch",
		"Neustart", "Konfiguration", "Dienst", "Protokoll", "Snapshot", "Replikation", "Grafana", "Traefik", "WireGuard", "Monitoring"}
	folders := []string{}
	for i := range 50 {
		folders = append(folders, e.folder("", fmt.Sprintf("Bereich %d", i)))
	}
	start := time.Now()
	const total = 10_000
	for i := range total {
		body := ""
		for j := range 300 { // etwa 2,5 KB Text
			body += words[(i*7+j*(i%13+1))%len(words)] + " "
			if j%12 == 0 {
				body += fmt.Sprintf("n%d.\n\n", (i*31+j)%5000)
			}
		}
		_, err := e.nodes.CreateEntry(context.Background(), e.admin, folders[i%50], "host", node.Content{
			Title: fmt.Sprintf("%s-%04d", words[i%20], i), Status: "active", Body: body, Tags: []string{words[i%7]},
			Interfaces: []network.Interface{{Name: "eth0", Addresses: []string{fmt.Sprintf("10.%d.%d.%d", i>>16, i>>8&255, i&255)}}}})
		e.check(err)
	}
	t.Logf("%d Einträge in %v angelegt", total, time.Since(start).Round(time.Millisecond))
	dir := t.TempDir()
	files, err := file.NewService(e.db, blob.NewLocal(dir), dir, 1<<20)
	e.check(err)
	for i := range 1000 { // Logs und Handbücher von je etwa 20 KB
		body := fmt.Sprintf("Datei %d\n", i) + strings.Repeat(strings.Join(words[i%10:i%10+9], " ")+"\n", 270)
		_, err := files.Upload(t.Context(), e.admin, file.Upload{Name: fmt.Sprintf("%s-%d.log", words[i%20], i), Body: strings.NewReader(body)})
		e.check(err)
	}
	e.check(e.nodes.SetRules(t.Context(), e.admin, folders[0], map[string]access.Level{"viewer": access.None}))

	s := search.NewService(e.db)
	for _, q := range []search.Query{{Text: "proxmox"}, {Text: "backup netzteil lüfter"}, {Text: "10.0.12"}, {Text: "roxmo"}, {Text: "n4711"}, {Text: "b"},
		{Text: "container", Status: "active", Tag: "backup", Folder: folders[7]}, {}} {
		for name, v := range map[string]access.Viewer{"admin": e.admin, "viewer": e.as("viewer")} {
			var times []time.Duration
			hits := 0
			for range 15 {
				q.Limit = 30
				from := time.Now()
				list, _, err := s.Search(t.Context(), v, q)
				e.check(err)
				times, hits = append(times, time.Since(from)), len(list)
			}
			slices.Sort(times)
			t.Logf("%-28q %-6s median %6.1f ms, langsamste %6.1f ms, %d Treffer", q.Text+q.Tag, name,
				float64(times[7].Microseconds())/1000, float64(times[14].Microseconds())/1000, hits)
			if times[7] > 100*time.Millisecond {
				t.Errorf("Ziel verfehlt: %q", q.Text)
			}
		}
	}
	from := time.Now()
	tree, err := e.nodes.Tree(t.Context(), e.as("viewer"))
	e.check(err)
	t.Logf("Baum mit %d Knoten in %v", len(tree), time.Since(from).Round(time.Millisecond))
}
