package transfer

import (
	"cmp"
	"context"
	"encoding/csv"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"racklore/internal/entrytype"
	"racklore/internal/inventory"
)

type CSVOptions struct {
	Types     []entrytype.Type
	Type      string // gefilterter Typ; nur dann gibt es Spalten für seine Felder
	Separator string // semicolon, comma oder tab
	Language  string
	Labels    map[string]string // Beschriftungen der Oberfläche
	Titles    map[string]string // lesbare Titel nach ID
	Columns   []string          // Auswahl; leer: alle. Unbekanntes wird übergangen
}

// CSV schreibt Einträge als Tabelle, die Excel ohne Nachfrage öffnet.
func CSV(entries []inventory.ListedEntry, o CSVOptions) Bundle {
	return Bundle{Name: "racklore-" + time.Now().Format(time.DateOnly) + ".csv", Write: func(ctx context.Context, w io.Writer) error {
		// Ohne diese Kennung hält Excel den Text nicht für UTF-8 und zerstört Umlaute.
		if _, err := io.WriteString(w, "\ufeff"); err != nil {
			return err
		}
		out := csv.NewWriter(w)
		out.Comma = map[string]rune{"comma": ',', "tab": '\t'}[o.Separator]
		if out.Comma == 0 {
			out.Comma = ';'
		}
		out.UseCRLF = true
		if err := o.write(ctx, out, entries); err != nil {
			return err
		}
		out.Flush()
		return out.Error()
	}}
}

func (o CSVOptions) write(ctx context.Context, w *csv.Writer, entries []inventory.ListedEntry) error {
	types := make(map[string]entrytype.Type, len(o.Types))
	for _, t := range o.Types {
		types[t.ID] = t
	}
	chosen := types[o.Type]
	var fields []entrytype.Field
	for _, f := range chosen.Fields {
		if !f.Kind.Structured() {
			fields = append(fields, f)
		}
	}
	label := func(key, fallback string) string { return cmp.Or(o.Labels[key], fallback) }
	own := func(t entrytype.Type, key, fallback string) string {
		if !t.Builtin {
			return fallback // eigene Typen beschriftet der Benutzer
		}
		return label(key, fallback)
	}

	type column struct {
		key, head string
		value     func(inventory.ListedEntry) string
	}
	columns := []column{
		{"type", label("type", "type"), func(e inventory.ListedEntry) string {
			t := types[e.TypeID]
			return own(t, "type_"+t.ID, t.Name)
		}},
		{"status", label("status", "status"), func(e inventory.ListedEntry) string {
			if e.Status == "" {
				return ""
			}
			return label("status_"+e.Status, e.Status)
		}},
		{"folder", label("folder", "folder"), func(e inventory.ListedEntry) string { return o.Titles[e.ParentID] }},
		{"interfaces", label("column_addresses", "addresses"), func(e inventory.ListedEntry) string { return strings.Join(e.Addresses, ", ") }},
		{"ports", label("column_ports", "ports"), func(e inventory.ListedEntry) string { return strings.Join(e.Ports, ", ") }},
	}
	for _, f := range fields {
		columns = append(columns, column{f.Key, own(chosen, "field_"+f.Key, f.Label), func(e inventory.ListedEntry) string {
			return o.value(chosen, f, e.Fields[f.Key], label, own)
		}})
	}
	columns = append(columns,
		column{"tags", label("tags", "tags"), func(e inventory.ListedEntry) string { return strings.Join(e.Tags, ", ") }},
		column{"updated", label("column_updated", "updated") + " (UTC)", func(e inventory.ListedEntry) string { return e.UpdatedAt.UTC().Format(time.DateTime) }})
	if len(o.Columns) > 0 {
		columns = slices.DeleteFunc(columns, func(c column) bool { return !slices.Contains(o.Columns, c.key) })
	}

	head := []string{label("title", "title")}
	for _, c := range columns {
		head = append(head, c.head)
	}
	if err := writeSafe(w, head); err != nil {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		row := []string{e.Title}
		for _, c := range columns {
			row = append(row, c.value(e))
		}
		if err := writeSafe(w, row); err != nil {
			return err
		}
	}
	return nil
}

func (o CSVOptions) value(t entrytype.Type, f entrytype.Field, value string, label func(string, string) string, own func(entrytype.Type, string, string) string) string {
	if value == "" {
		return ""
	}
	switch f.Kind {
	case entrytype.KindSize:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return value
		}
		return formatSize(n, o.Language)
	case entrytype.KindSelect:
		return own(t, "option_"+value, value)
	case entrytype.KindBool:
		if value == "true" {
			return label("yes", value)
		}
		return label("no", value)
	case entrytype.KindRef:
		return cmp.Or(o.Titles[value], label("no_access", ""))
	}
	return value
}

// formatSize schreibt Größen wie die Oberfläche: in der Zählweise, die kürzer ausfällt.
func formatSize(bytes int64, language string) string {
	scale := func(base float64, units ...string) (float64, string) {
		value, i := float64(bytes), 0
		for value >= base && i < len(units)-1 {
			value /= base
			i++
		}
		return value, units[i]
	}
	text := func(n float64, digits float64) string {
		return strconv.FormatFloat(math.Round(n*digits)/digits, 'f', -1, 64)
	}
	value, unit := scale(1000, "B", "kB", "MB", "GB", "TB", "PB")
	if v, u := scale(1024, "B", "KiB", "MiB", "GiB", "TiB", "PiB"); len(text(v, 1e6)) < len(text(value, 1e6)) {
		value, unit = v, u
	}
	out := text(value, 100)
	if language == "de" {
		out = strings.Replace(out, ".", ",", 1)
	}
	return out + " " + unit
}

// writeSafe verhindert, dass eine Tabellenkalkulation Zellen als Formel ausführt.
func writeSafe(w *csv.Writer, row []string) error {
	for i, cell := range row {
		if cell != "" && strings.ContainsRune("=+-@\t\r\n", rune(cell[0])) {
			row[i] = "'" + cell
		}
	}
	return w.Write(row)
}
