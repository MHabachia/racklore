package content

import (
	"strings"
	"testing"
)

const id = "01a2b504-723f-7bf8-b9ef-17e574b907e1"
const other = "01a2b504-723f-7bf8-b9ef-17e574b907e2"

func TestHTML(t *testing.T) {
	c := Context{
		Links:    map[string]Target{id: {Title: `Neuer "Titel"`, Href: "/e/" + id + "/neu"}},
		Snippets: map[string]string{id: "**Baustein** <script>x</script>\n\n{{block:" + other + "}}", other: "zu tief"},
	}
	tests := []struct {
		name, in          string
		contains, without []string
	}{
		{"Skript", "<script>alert(1)</script>", []string{"&lt;script&gt;"}, []string{"<script"}},
		{"Ereignis im HTML", `a <img src=x onerror=alert(1)>`, []string{"&lt;img"}, []string{"<img"}},
		{"Platzhalter bleibt sichtbar", "ssh root@<host>", []string{"root@&lt;host&gt;"}, nil},
		{"Kommentar bleibt verborgen", "a <!-- geheim --> b\n\n<!-- auch -->", nil, []string{"geheim", "auch"}},
		{"gefährlicher Link", "[x](javascript:alert(1))", nil, []string{"javascript:"}},
		{"data-Link", "[x](data:text/html;base64,PHNjcmlwdD4=)", nil, []string{"data:"}},
		{"Attributausbruch", "```\"onclick=alert(1)\nx\n```", nil, []string{`"onclick`}},
		{"Codesprache", "```bash\nls\n```", []string{`<code class="language-bash">`}, nil},
		{"Tabelle", "|a|b|\n|-|-|\n|1|2|", []string{"<table>", "<td>1</td>"}, nil},
		{"Checkliste", "- [x] fertig", []string{`type="checkbox"`, "checked"}, nil},
		{"externer Link", "[x](https://example.org)", []string{"noopener", "nofollow"}, nil},
		{"ssh-Link", "[x](ssh://pve)", []string{`href="ssh://pve"`}, nil},
		{"Hinweisbox", "> [!WARNING]\n> Erst **sichern**\n>\n> - a", []string{`<div class="callout warning">`, "<strong>sichern</strong>", "<li>a</li>"}, []string{"[!WARNING]", "blockquote"}},
		{"gewöhnliches Zitat", "> [!FOO]\n> x", []string{"<blockquote>", "[!FOO]"}, nil},
		{"Wiki-Link mit aktuellem Titel", "[[" + id + "|alt]]", []string{`class="wiki"`, `href="/e/` + id, "Neuer &#34;Titel&#34;"}, []string{"alt", "[["}},
		{"Wiki-Link in Tabelle", "|a|\n|-|\n|[[" + id + `\|alt]]|`, []string{`class="wiki"`}, []string{"[["}},
		{"Ziel nicht sichtbar", "[[" + other + "|<b>x</b>]]", []string{`<span class="wiki-missing">`, "&lt;b&gt;"}, []string{"href", "<b>"}},
		{"Wiki-Link im Code", "`[[" + id + "|alt]]`", []string{"|alt]]"}, []string{"wiki"}},
		{"Baustein", "vor\n\n{{block:" + id + "}}\n\nnach", []string{`<div class="snippet">`, "<strong>Baustein</strong>"}, []string{"<script", "zu tief"}},
		{"Bild aus Datei", "![x](/files/" + id + ")", []string{`src="/api/v1/files/` + id + `/content"`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HTML(tt.in, c)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range tt.contains {
				if !strings.Contains(got, s) {
					t.Errorf("%q fehlt in %q", s, got)
				}
			}
			for _, s := range tt.without {
				if strings.Contains(got, s) {
					t.Errorf("%q darf nicht in %q stehen", s, got)
				}
			}
		})
	}
}

func TestReferencesAndRewrite(t *testing.T) {
	body := "ä [[pve-01]] und `[[pve-01]]`\n\n| x |\n|---|\n| [[" + id + `\|alt]] | [[pve-01]] |` + "\n\n[d](/files/" + other + ")\n\n{{block:" + other + "}}"
	refs := References(body)
	// Der Verweis im Code zählt nicht, die überzählige Tabellenzelle fällt in GFM weg.
	if len(refs.Links) != 2 || len(refs.Files) != 1 || len(refs.Snippets) != 1 {
		t.Fatalf("%+v", refs)
	}
	for i := range refs.Links {
		refs.Links[i].Target, refs.Links[i].Title = id, "neu|er [x]"
	}
	got := RewriteLinks(body, refs.Links)
	if !strings.Contains(got, "ä [["+id+"|neu/er (x)]] und `[[pve-01]]`") || !strings.Contains(got, "| [["+id+`\|neu/er (x)]] |`) {
		t.Fatal(got)
	}
}

func TestText(t *testing.T) {
	got := Text("# Titel\n\nText **fett** [Link](https://x.example) [[" + id + "|pve]]\n\n```bash\nls -la\n```\n\n|a|\n|-|\n|zelle|")
	for _, s := range []string{"Titel", "Text fett Link pve", "ls -la", "zelle"} {
		if !strings.Contains(got, s) {
			t.Errorf("%q fehlt in %q", s, got)
		}
	}
	if strings.Contains(got, id) || strings.Contains(got, "**") {
		t.Errorf("Auszeichnung in %q", got)
	}
}
