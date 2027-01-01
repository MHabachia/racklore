package transfer_test

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strings"
	"testing"
	"time"

	"racklore/internal/entrytype"
	"racklore/internal/inventory"
	"racklore/internal/transfer"
	"racklore/web"
)

func rows(t *testing.T, o transfer.CSVOptions, entries ...inventory.ListedEntry) [][]string {
	t.Helper()
	labels, err := web.Labels(o.Language)
	if err != nil {
		t.Fatal(err)
	}
	o.Labels, o.Types = labels, append(entrytype.Builtins(), o.Types...)
	var b bytes.Buffer
	if err := transfer.CSV(entries, o).Write(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	text, ok := strings.CutPrefix(b.String(), "\ufeff")
	if !ok {
		t.Error("ohne Kennung für UTF-8")
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = map[string]rune{"semicolon": ';', "comma": ',', "tab": '\t'}[o.Separator]
	out, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCSV(t *testing.T) {
	at := time.Date(2026, 12, 31, 9, 5, 0, 0, time.UTC)
	host := inventory.ListedEntry{Title: `pve; "eins"`, TypeID: "host", Status: "active", ParentID: "f", Addresses: []string{"10.0.0.2", "10.0.0.3"}, Ports: []string{"22/tcp"},
		Fields: map[string]string{"ram": "17179869184", "disk": "1500000000000", "device_type": "mini_pc"}, Tags: []string{"küche", "x"}, UpdatedAt: at}
	for _, tt := range []struct {
		separator, language string
		head, row           string
	}{
		{"semicolon", "de", "Titel|Typ|Status|Ordner|IP-Adressen|Ports|Geräteart|Betriebssystem|CPU|RAM|Festplatte|Modell|Seriennummer|URL|Schlagworte|Geändert (UTC)",
			`pve; "eins"|Host|Aktiv|Büro|10.0.0.2, 10.0.0.3|22/tcp|Mini-PC|||16 GiB|1,5 TB||||küche, x|2026-12-31 09:05:00`},
		{"comma", "en", "", `pve; "eins"|Host|Active|Büro|10.0.0.2, 10.0.0.3|22/tcp|Mini PC|||16 GiB|1.5 TB||||küche, x|2026-12-31 09:05:00`},
	} {
		got := rows(t, transfer.CSVOptions{Type: "host", Separator: tt.separator, Language: tt.language, Titles: map[string]string{"f": "Büro"}}, host)
		if head := strings.Join(got[0], "|"); tt.head != "" && head != tt.head {
			t.Errorf("Kopf %s", head)
		}
		if row := strings.Join(got[1], "|"); row != tt.row {
			t.Errorf("erhalten %s", row)
		}
	}
	if got := rows(t, transfer.CSVOptions{Separator: "tab", Language: "de"}, host); len(got[0]) != 8 {
		t.Errorf("ohne Typ keine Feldspalten: %v", got[0])
	}
	got := rows(t, transfer.CSVOptions{Type: "host", Separator: "comma", Language: "de", Columns: []string{"title", "ram", "status", "gibt_es_nicht"}}, host)
	if head, row := strings.Join(got[0], "|"), strings.Join(got[1], "|"); head != "Titel|Status|RAM" || row != `pve; "eins"|Aktiv|16 GiB` {
		t.Errorf("Auswahl: %s / %s", head, row)
	}
}

func TestCSVFormulasAndOwnTypes(t *testing.T) {
	own := entrytype.Type{ID: "own", Name: "=Kamera", Category: entrytype.CategoryInfra, Fields: []entrytype.Field{
		{Key: "a", Label: "+Feld", Kind: entrytype.KindText}, {Key: "b", Label: "An", Kind: entrytype.KindBool}, {Key: "c", Label: "Ziel", Kind: entrytype.KindRef}}}
	e := inventory.ListedEntry{Title: "=1+1", TypeID: "own", Fields: map[string]string{"a": "\t=x", "b": "true", "c": "weg"}, Tags: []string{"@a", "-b"}}
	got := rows(t, transfer.CSVOptions{Types: []entrytype.Type{own}, Type: "own", Separator: "comma", Language: "de"}, e,
		inventory.ListedEntry{Title: "-5", TypeID: "own", Fields: map[string]string{"a": "a=1", "c": "da"}})
	if got[0][6] != "'+Feld" {
		t.Error(got[0])
	}
	if want := []string{"'=1+1", "'=Kamera", "", "", "", "", "'\t=x", "Ja", "Ziel nicht verfügbar", "'@a, -b"}; !slices.Equal(got[1][:10], want) {
		t.Errorf("%q", got[1])
	}
	if got[2][0] != "'-5" || got[2][6] != "a=1" {
		t.Errorf("%q", got[2])
	}
}
