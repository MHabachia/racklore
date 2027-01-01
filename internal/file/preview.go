package file

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"racklore/internal/content"
)

const (
	maxPreviewText  = 512 << 10
	maxIndexText    = 1 << 20
	maxRows         = 500
	maxColumns      = 60
	maxListed       = 2000
	maxDirectory    = 8 << 20   // Verzeichnis eines ZIP-Archivs
	maxDecompressed = 256 << 20 // beim Durchsuchen gepackter TAR-Archive
	maxOfficePart   = 20 << 20
	maxArchiveTime  = 5 * time.Second
)

var errLimit = errors.New("grenze erreicht")

type ArchiveEntry struct {
	Name     string     `json:"name"`
	Size     int64      `json:"size"`
	Dir      bool       `json:"dir"`
	Modified *time.Time `json:"modified,omitempty"`
}

type Preview struct {
	View      string         `json:"view" enum:"image,pdf,audio,video,markdown,table,text,archive,none"`
	Language  string         `json:"language"`
	Text      string         `json:"text"`
	HTML      string         `json:"html" doc:"bereinigt, nur bei Markdown"`
	Rows      [][]string     `json:"rows" nullable:"false"`
	Entries   []ArchiveEntry `json:"entries" nullable:"false"`
	Truncated bool           `json:"truncated"`
	Readable  bool           `json:"readable" doc:"false, wenn sich der Inhalt nicht auslesen ließ"`
}

// buildPreview liest nur begrenzt viel. Archive werden aufgelistet, nie entpackt.
func buildPreview(ctx context.Context, name string, d Detected, src io.ReaderAt, size int64) (Preview, error) {
	p := Preview{View: View(name, d.MIME, d.Category), Language: Language(name, d.MIME), Rows: [][]string{}, Entries: []ArchiveEntry{}, Readable: true}
	switch p.View {
	case ViewText, ViewMarkdown, ViewTable:
		text, cut, err := readText(io.NewSectionReader(src, 0, size), maxPreviewText)
		if err != nil {
			return p, err
		}
		p.Text, p.Truncated = text, cut
		if p.View == ViewMarkdown {
			p.HTML, err = content.HTML(text, content.Context{})
			return p, err
		}
		if p.View == ViewTable {
			p.Rows, cut, p.Readable = readTable(text, d.MIME)
			p.Truncated = p.Truncated || cut
			if !p.Readable {
				p.View, p.Readable = ViewText, true
			}
		}
	case ViewArchive:
		ctx, cancel := context.WithTimeout(ctx, maxArchiveTime)
		defer cancel()
		entries, cut, err := listArchive(ctx, name, d.MIME, src, size)
		p.Entries, p.Truncated = entries, cut
		p.Readable = err == nil // beschädigt, verschlüsselt oder ein Format ohne Unterstützung
	}
	return p, nil
}

// readText liest höchstens limit Bytes und wandelt sie in UTF-8 um.
func readText(r io.Reader, limit int) (text string, truncated bool, err error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return "", false, err
	}
	if len(data) > limit {
		data, truncated = data[:limit], true
	}
	return decode(data), truncated, nil
}

func decode(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		big := data[0] == 0xFE
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			if big {
				units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
			} else {
				units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
			}
		}
		return string(utf16.Decode(units))
	}
	// Das Abschneiden kann das letzte Zeichen zerteilt haben.
	for cut := 1; cut < utf8.UTFMax && cut < len(data) && !utf8.Valid(data); cut++ {
		if utf8.Valid(data[:len(data)-cut]) {
			data = data[:len(data)-cut]
		}
	}
	if utf8.Valid(data) {
		return strings.ReplaceAll(string(data), "\x00", "")
	}
	// Weder UTF-8 noch UTF-16: alte Dateien sind meist Latin-1, dessen Werte den ersten Unicode-Zeichen entsprechen.
	runes := make([]rune, 0, len(data))
	for _, b := range data {
		if b != 0 {
			runes = append(runes, rune(b))
		}
	}
	return string(runes)
}

func readTable(text, mime string) (rows [][]string, truncated, ok bool) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	first, _, _ := strings.Cut(text, "\n")
	best := 0
	for _, sep := range []rune{',', ';', '\t', '|'} {
		if n := strings.Count(first, string(sep)); n > best {
			best, r.Comma = n, sep
		}
	}
	if best == 0 && mime == "text/plain" {
		return [][]string{}, false, false
	}
	rows = [][]string{}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rows, truncated, true
		}
		if err != nil {
			return [][]string{}, false, false
		}
		if len(rows) == maxRows {
			return rows, true, true
		}
		if len(row) > maxColumns {
			row, truncated = row[:maxColumns], true
		}
		rows = append(rows, row)
	}
}

// budget bricht ab, sobald mehr als n Bytes gelesen wurden oder die Zeit abgelaufen ist.
type budget struct {
	ctx context.Context
	r   io.Reader
	at  io.ReaderAt
	n   int64
}

func (b *budget) spend(n int, err error) (int, error) {
	if b.n -= int64(n); b.n < 0 {
		return n, errLimit
	}
	return n, err
}

func (b *budget) Read(p []byte) (int, error) {
	if b.ctx.Err() != nil {
		return 0, errLimit
	}
	return b.spend(b.r.Read(p))
}

func (b *budget) ReadAt(p []byte, off int64) (int, error) {
	if b.ctx.Err() != nil {
		return 0, errLimit
	}
	return b.spend(b.at.ReadAt(p, off))
}

func listArchive(ctx context.Context, name, mime string, src io.ReaderAt, size int64) ([]ArchiveEntry, bool, error) {
	whole := io.NewSectionReader(src, 0, size)
	switch mime {
	case "application/zip", "application/java-archive", "application/jar":
		// Das Verzeichnis nennt bis zu Millionen Dateien; die Grenze hält den Speicherbedarf klein.
		z, err := zip.NewReader(&budget{ctx: ctx, at: src, n: maxDirectory}, size)
		if err != nil {
			return []ArchiveEntry{}, false, err
		}
		out := []ArchiveEntry{}
		for _, f := range z.File {
			if len(out) == maxListed {
				return out, true, nil
			}
			at := f.Modified
			out = append(out, entryOf(f.Name, int64(min(f.UncompressedSize64, 1<<62)), f.FileInfo().IsDir(), at))
		}
		return out, false, nil
	case "application/x-tar":
		return listTar(&budget{ctx: ctx, r: bufio.NewReader(whole), n: maxDecompressed})
	case "application/gzip":
		gz, err := gzip.NewReader(&budget{ctx: ctx, r: bufio.NewReader(whole), n: size + 1})
		if err != nil {
			return []ArchiveEntry{}, false, err
		}
		inner := gz.Name
		out, cut, err := listTar(&budget{ctx: ctx, r: gz, n: maxDecompressed})
		if err != nil { // kein TAR, sondern eine einzelne gepackte Datei
			if inner == "" {
				inner = strings.TrimSuffix(name, path.Ext(name))
			}
			return []ArchiveEntry{entryOf(inner, -1, false, gz.ModTime)}, false, nil
		}
		return out, cut, nil
	case "application/x-bzip2":
		return listTar(&budget{ctx: ctx, r: bzip2.NewReader(bufio.NewReader(whole)), n: maxDecompressed})
	}
	return []ArchiveEntry{}, false, errors.ErrUnsupported
}

func listTar(r io.Reader) ([]ArchiveEntry, bool, error) {
	out := []ArchiveEntry{}
	for tr := tar.NewReader(r); ; {
		h, err := tr.Next()
		switch {
		case errors.Is(err, io.EOF):
			if len(out) == 0 {
				return out, false, io.ErrUnexpectedEOF
			}
			return out, false, nil
		case errors.Is(err, errLimit):
			return out, true, nil
		case err != nil:
			return out, len(out) > 0, err
		case len(out) == maxListed:
			return out, true, nil
		}
		out = append(out, entryOf(h.Name, h.Size, h.FileInfo().IsDir(), h.ModTime))
	}
}

func entryOf(name string, size int64, dir bool, at time.Time) ArchiveEntry {
	name = strings.ToValidUTF8(name, "\uFFFD")
	if utf8.RuneCountInString(name) > 500 {
		name = string([]rune(name)[:500]) + "…"
	}
	e := ArchiveEntry{Name: name, Size: size, Dir: dir}
	if at.Year() > 1980 && at.Year() < 2200 {
		at = at.UTC()
		e.Modified = &at
	}
	return e
}

// extractText liest Text für die Suche. Was sich nicht lesen lässt, ist kein Fehler, sondern bleibt unauffindbar.
func extractText(ctx context.Context, d Detected, src io.ReaderAt, size int64) string {
	if textual(d.MIME) {
		text, _, err := readText(io.NewSectionReader(src, 0, size), maxIndexText)
		if err != nil {
			return ""
		}
		return text
	}
	if d.Category != Office {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, maxArchiveTime)
	defer cancel()
	directory := &budget{ctx: ctx, at: src, n: maxDirectory}
	z, err := zip.NewReader(directory, size)
	if err != nil {
		return "" // altes Binärformat oder verschlüsselt
	}
	directory.n = size + maxDirectory // ab hier begrenzen maxOfficePart und die Zeit
	var out strings.Builder
	for _, f := range z.File {
		if !officePart(f.Name) || out.Len() >= maxIndexText {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		xmlText(&budget{ctx: ctx, r: r, n: maxOfficePart}, &out)
		r.Close()
	}
	return out.String()[:min(out.Len(), maxIndexText)]
}

func officePart(name string) bool {
	switch name {
	case "word/document.xml", "word/footnotes.xml", "xl/sharedStrings.xml", "content.xml":
		return true
	}
	ok, _ := path.Match("ppt/slides/slide*.xml", name) // das Muster ist fest und gültig
	return ok
}

func xmlText(r io.Reader, out *strings.Builder) {
	d := xml.NewDecoder(r)
	d.Strict = false
	for out.Len() < maxIndexText {
		// RawToken führt keinen Stapel, tiefe Verschachtelung kostet also keinen Speicher.
		t, err := d.RawToken()
		if err != nil {
			return
		}
		switch t := t.(type) {
		case xml.CharData:
			out.Write(t)
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "h", "si", "tab", "br", "table-cell", "tc":
				out.WriteByte('\n')
			}
		}
	}
}
