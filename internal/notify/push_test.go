package notify

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestEveryEventHasAText(t *testing.T) {
	for _, e := range append([]string{pingEvent}, Events...) {
		if p := phrases[e]; p.de == "" || p.en == "" {
			t.Errorf("%s ohne Text", e)
		}
	}
}

func TestQuietEntriesDoNotRing(t *testing.T) {
	phone, program := Webhook{Kind: KindNtfy}, Webhook{Kind: KindWebhook}
	for _, status := range []string{"maintenance", "planned", "retired"} {
		if phone.Wants("check.down", status) || !program.Wants("check.down", status) || !phone.Wants("entry.status", status) {
			t.Error(status)
		}
	}
	if !phone.Wants("check.down", "active") || (Webhook{Kind: KindNtfy, Events: []string{"check.up"}}).Wants("check.down", "active") {
		t.Error("auswahl missachtet")
	}
}

func TestOldPushIsDropped(t *testing.T) {
	now := time.Now()
	s := &Service{now: func() time.Time { return now }}
	d := &Delivery{State: "pending", CreatedAt: now.Add(-pushFor - time.Minute)}
	s.send(t.Context(), Webhook{Kind: KindNtfy}, d) // ohne Client: Ein Zustellversuch würde abstürzen
	if d.State != "failed" || d.Error != "expired" || d.Attempts != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestShorten(t *testing.T) {
	if got := shorten(strings.Repeat("ä", 200), 101); !utf8.ValidString(got) || len(got) > 110 {
		t.Fatalf("%q", got)
	}
}
