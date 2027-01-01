// Package tag vereinheitlicht Schlagworte für Einträge und Dateien.
package tag

import (
	"slices"
	"strings"
	"unicode/utf8"

	"racklore/internal/problem"
)

const (
	maxTags = 32
	maxLen  = 50
)

// Clean sorgt dafür, dass "Proxmox" und "proxmox" nicht nebeneinander stehen.
func Clean(in []string, bad *problem.Validation) []string {
	out := []string{}
	for _, t := range in {
		t = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(t, ",", " ")), "-"))
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if utf8.RuneCountInString(t) > maxLen {
			bad.Add("tags", "too_long")
			continue
		}
		out = append(out, t)
	}
	if len(out) > maxTags {
		bad.Add("tags", "too_many")
	}
	slices.Sort(out)
	return out
}
