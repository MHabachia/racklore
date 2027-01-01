package file

import (
	"bufio"
	"bytes"
	"path"
	"regexp"
	"strings"

	"github.com/gabriel-vasile/mimetype"
)

// Kategorien, stabil und in der Oberfläche übersetzt.
const (
	Images   = "image"
	PDFs     = "pdf"
	Office   = "office"
	Configs  = "config"
	Scripts  = "script"
	Logs     = "log"
	Archives = "archive"
	Media    = "media"
	Diagrams = "diagram"
	Other    = "other"
)

// headSize genügt für alle Signaturen; Office-Dateien geben sich erst nach einigen Kilobyte zu erkennen.
const headSize = 64 << 10

func init() { mimetype.SetLimit(headSize) }

// Sprachen nach Endung oder Dateiname, wie sie highlight.js kennt.
var (
	configNames = map[string]string{
		".yml": "yaml", ".yaml": "yaml", ".json": "json", ".jsonc": "json", ".toml": "ini", ".ini": "ini", ".conf": "ini", ".cfg": "ini",
		".cnf": "ini", ".env": "ini", ".properties": "ini", ".service": "ini", ".timer": "ini", ".socket": "ini", ".mount": "ini",
		".network": "ini", ".netdev": "ini", ".xml": "xml", ".tf": "terraform", ".tfvars": "terraform", ".hcl": "terraform", ".rules": "ini",
		".rsc": "", ".zone": "", "dockerfile": "dockerfile", "containerfile": "dockerfile", "caddyfile": "nginx", "nginx.conf": "nginx",
		"makefile": "makefile", ".gitignore": "", ".dockerignore": "", ".editorconfig": "ini", "hosts": "", "fstab": "", "crontab": "",
	}
	scriptNames = map[string]string{
		".sh": "bash", ".bash": "bash", ".zsh": "bash", ".fish": "bash", ".ps1": "powershell", ".psm1": "powershell", ".bat": "", ".cmd": "",
		".py": "python", ".js": "javascript", ".mjs": "javascript", ".ts": "typescript", ".go": "go", ".rb": "", ".pl": "", ".lua": "lua",
		".php": "", ".sql": "sql", ".awk": "",
	}
	diagramNames = map[string]string{".drawio": "xml", ".dio": "xml", ".excalidraw": "json", ".puml": "", ".plantuml": "", ".mmd": "mermaid", ".mermaid": "mermaid", ".dot": "", ".gv": ""}
	otherNames   = map[string]string{".html": "xml", ".htm": "xml", ".css": "css", ".diff": "diff", ".patch": "diff"}
	officeMIMEs  = regexp.MustCompile(`^application/(vnd\.(openxmlformats-officedocument|oasis\.opendocument|ms-(excel|powerpoint|word|outlook)|apple\.(pages|numbers|keynote))|msword|rtf|x-ole-storage|epub\+zip)|^text/rtf`)
	archiveMIMEs = regexp.MustCompile(`^application/(zip|gzip|x-tar|x-bzip2?|x-7z-compressed|x-rar-compressed|vnd\.rar|x-xz|zstd|lzip|x-cpio|x-iso9660-image|java-archive|jar|x-rpm|vnd\.debian\.binary-package|x-archive|vnd\.ms-cab-compressed)$`)
	logName      = regexp.MustCompile(`(?i)(\.log(\.\d+)?|^syslog(\.\d+)?|^messages|^dmesg)$`)
	logLine      = regexp.MustCompile(`^\W{0,2}(\d{4}-\d\d-\d\d[T ]\d\d:\d\d|\d\d/[A-Z][a-z]{2}/\d{4}:\d\d:|[A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d )|^\S+ \S+ \S+ \[\d\d/[A-Z][a-z]{2}/\d{4}:`)
	shebang      = regexp.MustCompile(`^#! ?/\S*(sh|python|node|perl|ruby|lua|php|awk|env)\b`)
)

type Detected struct{ MIME, Category string }

// Detect urteilt nach dem Inhalt. Der Name entscheidet nur zwischen Arten von Text, die sich
// am Inhalt nicht unterscheiden lassen.
func Detect(name string, head []byte) Detected {
	m := mimetype.Detect(head)
	mime := base(m.String())
	switch {
	case mime == "application/vnd.visio" || strings.HasPrefix(mime, "application/vnd.ms-visio"):
		return Detected{mime, Diagrams}
	case strings.HasPrefix(mime, "image/"):
		return Detected{mime, Images}
	case mime == "application/pdf":
		return Detected{mime, PDFs}
	case strings.HasPrefix(mime, "audio/"), strings.HasPrefix(mime, "video/"), mime == "application/ogg":
		return Detected{mime, Media}
	case officeMIMEs.MatchString(mime):
		return Detected{mime, Office}
	case archiveMIMEs.MatchString(mime):
		return Detected{mime, Archives}
	case isText(m):
		return Detected{mime, textCategory(name, mime, head)}
	}
	return Detected{mime, Other}
}

func base(mime string) string {
	mime, _, _ = strings.Cut(mime, ";")
	return strings.TrimSpace(mime)
}

func isText(m *mimetype.MIME) bool {
	for ; m != nil; m = m.Parent() {
		if m.Is("text/plain") {
			return true
		}
	}
	return false
}

func textCategory(name, mime string, head []byte) string {
	_, isDiagram := lookup(diagramNames, name)
	_, isScript := lookup(scriptNames, name)
	_, isConfig := lookup(configNames, name)
	start := head[:min(len(head), 4096)]
	switch {
	case isDiagram, bytes.Contains(start, []byte("<mxfile")), bytes.Contains(start, []byte(`"type": "excalidraw"`)), bytes.Contains(start, []byte(`"type":"excalidraw"`)):
		return Diagrams
	case logName.MatchString(name):
		return Logs
	case isScript, shebang.Match(head):
		return Scripts
	case isConfig:
		return Configs
	case mime == "text/csv", mime == "text/tab-separated-values", ext(name) == ".csv", ext(name) == ".tsv":
		return Office
	case looksLikeLog(head):
		return Logs
	}
	return Other
}

// looksLikeLog erkennt Protokolle ohne passende Endung daran, dass die meisten Zeilen mit einer Zeit beginnen.
func looksLikeLog(head []byte) bool {
	lines, hits := 0, 0
	for s := bufio.NewScanner(bytes.NewReader(head)); s.Scan() && lines < 40; {
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		lines++
		if logLine.Match(s.Bytes()) {
			hits++
		}
	}
	return lines >= 3 && hits*2 > lines
}

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

func lookup(table map[string]string, name string) (string, bool) {
	name = strings.ToLower(name)
	if l, ok := table[name]; ok {
		return l, true
	}
	if e := path.Ext(name); e != "" {
		if l, ok := table[e]; ok {
			return l, true
		}
	}
	// compose.yaml.bak oder .env.example: die vorletzte Endung sagt mehr.
	if inner := path.Ext(strings.TrimSuffix(name, path.Ext(name))); inner != "" {
		l, ok := table[inner]
		return l, ok
	}
	return "", false
}

// Language liefert die Sprache für die Einfärbung.
func Language(name, mime string) string {
	for _, table := range []map[string]string{diagramNames, scriptNames, configNames, otherNames} {
		if l, ok := lookup(table, name); ok {
			return l
		}
	}
	switch mime {
	case "text/html", "text/xml", "image/svg+xml":
		return "xml"
	case "application/json":
		return "json"
	case "text/x-shellscript":
		return "bash"
	case "text/x-python":
		return "python"
	}
	return ""
}

// Arten der Vorschau.
const (
	ViewImage    = "image"
	ViewPDF      = "pdf"
	ViewAudio    = "audio"
	ViewVideo    = "video"
	ViewMarkdown = "markdown"
	ViewTable    = "table"
	ViewText     = "text"
	ViewArchive  = "archive"
	ViewNone     = "none"
)

// rasterImages zeigt der Browser an, ohne dass sie Skripte enthalten könnten.
var rasterImages = map[string]bool{
	"image/png": true, "image/vnd.mozilla.apng": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"image/avif": true, "image/bmp": true, "image/x-icon": true,
}

func View(name, mime, category string) string {
	switch {
	case rasterImages[mime], mime == "image/svg+xml":
		return ViewImage
	case mime == "application/pdf":
		return ViewPDF
	case strings.HasPrefix(mime, "audio/"), mime == "application/ogg":
		return ViewAudio
	case strings.HasPrefix(mime, "video/"):
		return ViewVideo
	case category == Archives:
		return ViewArchive
	case ext(name) == ".md", ext(name) == ".markdown":
		if textual(mime) {
			return ViewMarkdown
		}
	case category == Office && (mime == "text/csv" || mime == "text/tab-separated-values" || mime == "text/plain"):
		return ViewTable
	}
	if textual(mime) {
		return ViewText
	}
	return ViewNone
}

// textual gilt für gespeicherte Typen; mimetype kennt für jeden davon die Abstammung.
func textual(mime string) bool { return isText(mimetype.Lookup(mime)) }

// Delivery legt fest, wie ein Inhalt ausgeliefert wird. Nur was keine Skripte enthalten kann, darf der
// Browser direkt anzeigen. SVG behält seinen Typ, weil <img> es sonst nicht darstellt; HTML nie.
func Delivery(mime string) (contentType string, inline bool) {
	switch {
	case rasterImages[mime], strings.HasPrefix(mime, "audio/"), strings.HasPrefix(mime, "video/"), mime == "application/ogg":
		return mime, true
	case mime == "image/svg+xml", mime == "application/pdf":
		return mime, false
	case textual(mime):
		return "text/plain", false
	}
	return "application/octet-stream", false
}
