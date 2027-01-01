// Package web bettet die gebaute Oberfläche und ihre Beschriftungen in das Programm ein.
package web

import (
	"embed"
	"encoding/json"
	"io/fs"
)

//go:embed all:build
var build embed.FS

//go:embed messages/de.json messages/en.json
var messages embed.FS

// Files liefert den statischen Build. Ohne vorherigen Frontend-Build ist er leer.
func Files() (fs.FS, error) { return fs.Sub(build, "build") }

// Labels liefert die Beschriftungen der Oberfläche. Ausgaben des Servers heißen dadurch wie dort.
func Labels(language string) (map[string]string, error) {
	data, err := messages.ReadFile("messages/" + language + ".json")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	return out, json.Unmarshal(data, &out)
}
