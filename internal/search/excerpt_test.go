package search

import (
	"strings"
	"testing"
	"time"
)

func render(s []Segment) string {
	var b strings.Builder
	for _, x := range s {
		if x.Hit {
			b.WriteString("<" + x.Text + ">")
		} else {
			b.WriteString(x.Text)
		}
	}
	return b.String()
}

func TestExcerpt(t *testing.T) {
	long := strings.Repeat("wort ", 20)
	for _, tt := range []struct{ text, words, want string }{
		{"Der Lüfter im\nNetzteil ist laut", "luf netz", "Der <Lüfter> im <Netzteil> ist laut"},
		{"gw 10.0.10.1 und 10.0.12.7 aktiv", "10.0.12", "…10.0.10.1 und <10.0.12>.7 aktiv"},
		{long + "Ziel " + long, "ziel", "…wort wort wort wort <Ziel> " + strings.TrimSpace(strings.Repeat("wort ", 13)) + "…"},
		{"backup allein. " + long + "backup und switch", "backup switch", "…wort wort wort wort <backup> und <switch>"},
		{strings.Repeat("ä", 40_000) + " treffer", "treffer", "…" + strings.Repeat("ä", 50) + " <treffer>"},
		{"eyJ" + strings.Repeat("a", 5000) + " ende", "eyj", "<eyJ" + strings.Repeat("a", 97) + "> ende"},
		{"nichts dabei", "fehlt", ""}, {"", "a", ""}, {"text", "?!", ""},
	} {
		if got := render(Excerpt(tt.text, strings.Fields(tt.words))); got != tt.want {
			t.Errorf("%.30q %q:\n%q\n%q", tt.text, tt.words, got, tt.want)
		}
	}
}

func TestExcerptIsFastOnRepetitiveLogs(t *testing.T) {
	log := strings.Repeat("Netzteil Lüfter Backup gestartet ohne Fehler\n", 20_000)
	from := time.Now()
	for range 30 {
		Excerpt(log, []string{"backup", "netzteil", "fehlt"})
	}
	t.Logf("30 Ausschnitte in %v", time.Since(from))
	if time.Since(from) > 2*time.Second {
		t.Error("zu langsam")
	}
}
