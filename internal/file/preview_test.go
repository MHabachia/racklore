package file

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"
)

func preview(t *testing.T, name string, data []byte) Preview {
	t.Helper()
	p, err := buildPreview(t.Context(), name, Detect(name, data[:min(len(data), headSize)]), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestArchiveListing(t *testing.T) {
	p := preview(t, "a.zip", zipOf(t, map[string]string{"../../etc/passwd": "x", "ordner/a.txt": "hallo"}))
	if len(p.Entries) != 2 || !p.Readable || p.Truncated {
		t.Fatalf("%+v", p)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "etc/hosts", Size: 2, Mode: 0o644, ModTime: time.Now()}); err != nil {
		t.Fatal(err)
	}
	tw.Write([]byte("ab"))
	tw.Close()
	gz.Close()
	if p = preview(t, "a.tar.gz", buf.Bytes()); len(p.Entries) != 1 || p.Entries[0].Name != "etc/hosts" || p.Entries[0].Size != 2 {
		t.Fatalf("%+v", p)
	}
	buf.Reset()
	gz = gzip.NewWriter(&buf)
	gz.Write([]byte("nur text"))
	gz.Close()
	if p = preview(t, "dump.sql.gz", buf.Bytes()); len(p.Entries) != 1 || p.Entries[0].Name != "dump.sql" || !p.Readable {
		t.Fatalf("%+v", p)
	}
	if p = preview(t, "kaputt.zip", []byte("PK\x03\x04 unsinn")); p.Readable {
		t.Fatalf("beschädigtes Archiv gilt als lesbar: %+v", p)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// measure prüft Zeit und angeforderten Speicher einer Auswertung.
func measure(t *testing.T, limitMB uint64, fn func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	fn()
	runtime.ReadMemStats(&after)
	used := (after.TotalAlloc - before.TotalAlloc) >> 20
	t.Logf("%v, %d MB angefordert", time.Since(start).Round(time.Millisecond), used)
	if time.Since(start) > maxArchiveTime+2*time.Second || used > limitMB {
		t.Errorf("Grenzen überschritten: %v, %d MB", time.Since(start), used)
	}
}

func TestDecompressionBombs(t *testing.T) {
	t.Run("tar.gz mit 2 GB Nullen", func(t *testing.T) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		const size = 2 << 30
		if err := tw.WriteHeader(&tar.Header{Name: "gross", Size: size, Mode: 0o644}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(tw, zeros{}, size); err != nil {
			t.Fatal(err)
		}
		if err := tw.WriteHeader(&tar.Header{Name: "danach", Mode: 0o644}); err != nil {
			t.Fatal(err)
		}
		tw.Close()
		gz.Close()
		measure(t, 50, func() {
			if p := preview(t, "bombe.tar.gz", buf.Bytes()); !p.Truncated || len(p.Entries) != 1 {
				t.Errorf("%d Einträge, gekürzt %v", len(p.Entries), p.Truncated)
			}
		})
	})
	t.Run("zip mit 300.000 Einträgen", func(t *testing.T) {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for range 300_000 {
			if _, err := w.CreateRaw(&zip.FileHeader{Name: "a"}); err != nil {
				t.Fatal(err)
			}
		}
		w.Close()
		measure(t, 200, func() {
			if p := preview(t, "viele.zip", buf.Bytes()); len(p.Entries) > maxListed || p.Readable {
				t.Errorf("%d Einträge, lesbar %v", len(p.Entries), p.Readable)
			}
		})
	})
	t.Run("docx mit 1 GB XML", func(t *testing.T) {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, err := w.Create("[Content_Types].xml")
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("<Types/>"))
		if f, err = w.Create("word/document.xml"); err != nil {
			t.Fatal(err)
		}
		chunk := []byte(strings.Repeat("<a>", 1<<18))
		for range 1 << 30 / len(chunk) {
			f.Write(chunk)
		}
		w.Close()
		data := buf.Bytes()
		d := Detect("x.docx", data[:headSize])
		if d.Category != Office {
			t.Fatalf("%+v", d)
		}
		measure(t, 700, func() { extractText(t.Context(), d, bytes.NewReader(data), int64(len(data))) })
	})
}

func TestText(t *testing.T) {
	utf16 := []byte{0xFF, 0xFE, 'a', 0, 0xFC, 0}
	for name, tt := range map[string]struct {
		data []byte
		want string
	}{
		"utf-8": {[]byte("grün"), "grün"}, "bom": {[]byte("\xEF\xBB\xBFa"), "a"}, "utf-16": {utf16, "aü"},
		"latin-1": {[]byte("gr\xfcn und mehr"), "grün und mehr"}, "zerteilt": {[]byte("abc€")[:5], "abc"}, "leer": {nil, ""},
	} {
		if got := decode(tt.data); got != tt.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	p := preview(t, "gross.log", bytes.Repeat([]byte("zeile\n"), 200_000))
	if !p.Truncated || len(p.Text) != maxPreviewText {
		t.Errorf("gekürzt %v, %d Bytes", p.Truncated, len(p.Text))
	}
}

func TestTableAndMarkdown(t *testing.T) {
	p := preview(t, "a.csv", []byte("Name;IP\n\"pve; 01\";10.0.0.1\n"))
	if p.View != ViewTable || len(p.Rows) != 2 || p.Rows[1][0] != "pve; 01" {
		t.Fatalf("%+v", p)
	}
	p = preview(t, "a.md", []byte("# Hi\n<script>alert(1)</script>\n[x](javascript:alert(1))"))
	if !strings.Contains(p.HTML, "<h1") || strings.Contains(p.HTML, "<script") || strings.Contains(p.HTML, "javascript:") {
		t.Fatalf("%s", p.HTML)
	}
}

func TestOfficeText(t *testing.T) {
	data := zipOf(t, map[string]string{"[Content_Types].xml": "<Types/>",
		"word/document.xml": `<w:document><w:p><w:r><w:t>Netz</w:t></w:r><w:r><w:t>teil</w:t></w:r></w:p><w:p><w:t>tauschen</w:t></w:p></w:document>`})
	if got := strings.Fields(extractText(t.Context(), Detect("a.docx", data), bytes.NewReader(data), int64(len(data)))); len(got) != 2 || got[0] != "Netzteil" {
		t.Fatalf("%q", got)
	}
}
