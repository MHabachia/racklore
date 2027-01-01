package entrytype

import (
	"strings"
	"testing"
)

func TestNormalizeValue(t *testing.T) {
	tests := []struct {
		kind      Kind
		in        string
		want      string
		code      string
		wantIsNum bool
	}{
		{KindNumber, "3,5", "3.5", "", true},
		{KindNumber, "NaN", "", "invalid_number", false},
		{KindSize, "128 GB", "128000000000", "", true},
		{KindSize, "1.5GiB", "1610612736", "", true},
		{KindSize, "2t", "2000000000000", "", true},
		{KindSize, "0", "0", "", true},
		{KindSize, "9999999 PB", "", "invalid_size", false},
		{KindSize, "viel", "", "invalid_size", false},
		{KindIP, "::ffff:10.0.0.1", "10.0.0.1", "", false},
		{KindIP, "10.0.0.256", "", "invalid_ip", false},
		{KindIP, "fe80::1%eth0", "", "invalid_ip", false},
		{KindCIDR, "10.0.10.7/24", "10.0.10.0/24", "", false},
		{KindURL, "https://pve.lan:8006", "https://pve.lan:8006", "", false},
		{KindURL, "javascript:alert(1)", "", "invalid_url", false},
		{KindURL, "javascript://x/%0aalert(1)", "", "invalid_url", false},
		{KindURL, "https://admin:geheim@nas.lan", "", "url_with_password", false},
		{KindDate, "2026-02-30", "", "invalid_date", false},
		{KindBool, "ja", "", "invalid_option", false},
		{KindSelect, "c", "", "invalid_option", false},
		{KindRef, "x", "", "invalid_ref", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind)+" "+tt.in, func(t *testing.T) {
			v, code := Field{Kind: tt.kind, Options: []string{"a", "b"}}.Normalize(tt.in)
			if v.Text != tt.want || code != tt.code || (v.Num != nil) != tt.wantIsNum {
				t.Errorf("erhalten %q code %q num %v", v.Text, code, v.Num)
			}
		})
	}
}

func TestBuiltinsAreConsistent(t *testing.T) {
	ids := map[string]bool{}
	for _, b := range Builtins() {
		if ids[b.ID] {
			t.Errorf("Typ %s doppelt", b.ID)
		}
		ids[b.ID] = true
		for _, f := range b.Fields {
			if ids[f.ID] {
				t.Errorf("Feld %s doppelt", f.ID)
			}
			ids[f.ID] = true
		}
	}
}

// Der Feldfilter sucht nach Teilen: "pc" fände sonst auch "mini_pc".
func TestDeviceTypesAreDistinct(t *testing.T) {
	for _, a := range deviceTypes {
		for _, b := range deviceTypes {
			if a != b && strings.Contains(b, a) {
				t.Errorf("%q steckt in %q", a, b)
			}
		}
	}
}
