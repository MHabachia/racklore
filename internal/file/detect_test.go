package file

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	// [Content_Types].xml muss vorn stehen, wie es Office schreibt.
	for _, first := range []bool{true, false} {
		for name, body := range files {
			if (name == "[Content_Types].xml" || name == "mimetype") != first {
				continue
			}
			f, err := w.Create(name)
			if err == nil {
				_, err = f.Write([]byte(body))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDetect(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	docx := string(zipOf(t, map[string]string{"[Content_Types].xml": "<Types/>", "word/document.xml": "<w:document/>"}))
	log := strings.Repeat("2026-01-02T03:04:05Z info gestartet\n", 5)
	for _, tt := range []struct{ name, data, category, view string }{
		{"foto.png", png, Images, ViewImage},
		{"tarnung.txt", png, Images, ViewImage}, // der Inhalt zählt
		{"foto.png", "<html><script>alert(1)</script></html>", Other, ViewText},
		{"logo.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`, Images, ViewImage},
		{"handbuch.pdf", "%PDF-1.7\n", PDFs, ViewPDF},
		{"brief.docx", docx, Office, ViewNone},
		{"daten.zip", string(zipOf(t, map[string]string{"a.txt": "a"})), Archives, ViewArchive},
		{"ton.mp3", "ID3\x03\x00\x00\x00\x00\x02\x00", Media, ViewAudio},
		{"docker-compose.yml", "services:\n  web:\n    image: x\n", Configs, ViewText},
		{"Dockerfile", "FROM alpine\n", Configs, ViewText},
		{"compose.yaml.bak", "a: 1\n", Configs, ViewText},
		{"interfaces", "auto eth0\n", Other, ViewText},
		{"backup.sh", "echo hi\n", Scripts, ViewText},
		{"backup", "#!/usr/bin/env python3\nprint(1)\n", Scripts, ViewText},
		{"syslog.1", "x\n", Logs, ViewText},
		{"ausgabe.txt", log, Logs, ViewText},
		{"liste.csv", "a;b\n1;2\n", Office, ViewTable},
		{"README.md", "# Titel\n", Other, ViewMarkdown},
		{"netz.drawio", "<mxfile><diagram/></mxfile>", Diagrams, ViewText},
		{"leer", "", Other, ViewText},
		{"rom.bin", "\x00\x01\x02\x03\xff\xfe\xfd", Other, ViewNone},
	} {
		d := Detect(tt.name, []byte(tt.data))
		if view := View(tt.name, d.MIME, d.Category); d.Category != tt.category || view != tt.view {
			t.Errorf("%s: %s %s %s", tt.name, d.MIME, d.Category, view)
		}
	}
}

func TestDeliveryNeverRendersActiveContent(t *testing.T) {
	for _, tt := range []struct {
		data, contentType string
		inline            bool
	}{
		{"<!DOCTYPE html><html><script>x</script>", "text/plain", false},
		{`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><script>x</script></html>`, "text/plain", false},
		{`<svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml", false},
		{"%PDF-1.7", "application/pdf", false},
		{"\x7fELF\x02\x01\x01", "application/octet-stream", false},
		{"\x89PNG\r\n\x1a\n", "image/png", true},
	} {
		d := Detect("x", []byte(tt.data))
		if ct, inline := Delivery(d.MIME); ct != tt.contentType || inline != tt.inline {
			t.Errorf("%.20q (%s): %s inline=%v", tt.data, d.MIME, ct, inline)
		}
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd": "passwd", `C:\Users\x\a.txt`: "a.txt", "..": "", "/": "", ".": "", " a.txt ": "a.txt",
		"a\x00b\n.txt": "ab.txt", "rechnung\u202Efdp.exe": "rechnungfdp.exe", "\xff.txt": ".txt", "": "",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("%q: %q statt %q", in, got, want)
		}
	}
}
