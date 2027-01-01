package discovery

import (
	_ "embed"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"racklore/internal/entrytype"
	"racklore/internal/network"
)

// Aus github.com/silverwind/oui-data, siehe vendors/LICENSE. Enthalten sind nur Hersteller, die im Homelab vorkommen.
//
//go:embed vendors/prefixes.txt
var vendorList string

var vendorPrefixes = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(vendorList) {
		name, list, _ := strings.Cut(strings.TrimSpace(line), "\t")
		for prefix := range strings.FieldsSeq(list) {
			out[prefix] = name
		}
	}
	return out
})

// vendorOf nennt den Hersteller einer Netzwerkkarte. Zufällige Adressen, wie Handys sie benutzen, haben keinen.
func vendorOf(mac string) string {
	digits := strings.ReplaceAll(mac, ":", "")
	if len(digits) != 12 {
		return ""
	}
	if first, err := strconv.ParseUint(digits[:2], 16, 8); err != nil || first&2 != 0 {
		return ""
	}
	// Kleine Hersteller besitzen nur einen Teil eines Blocks, deshalb zählt der längste Treffer.
	for _, n := range []int{9, 7, 6} {
		if name := vendorPrefixes()[digits[:n]]; name != "" {
			return name
		}
	}
	return ""
}

func vendor(nics []network.Interface) string {
	for _, nic := range nics {
		if name := vendorOf(nic.MAC); name != "" {
			return name
		}
	}
	return ""
}

type namePattern struct {
	kind    string
	pattern *regexp.Regexp
}

// byName: Nur ganze Wörter, der erste Treffer zählt. "Brother Scanner PC" ist ein Drucker, "Nintendo Switch" eine Konsole.
var byName = func() (out []namePattern) {
	for _, x := range [][2]string{
		{"printer", `drucker|printer|laserjet|officejet|deskjet|brother|mfc|epson|canon`},
		{"camera", `kamera|camera|cam|webcam|ipcam|doorbell|reolink`},
		{"console", `playstation|ps[345]|xbox|nintendo`},
		{"nas", `nas|omv|openmediavault|truenas|synology|diskstation|qnap|unraid`},
		{"firewall", `firewall|opnsense|pfsense`},
		{"modem", `modem`},
		{"access_point", `ap|access ?point|uap|u[67]`},
		{"ups", `ups|usv`},
		{"smart_home", `shelly\w*|hue|tado|homematic|tasmota|wled|zigbee|steckdose|plug|thermostat`},
		{"iot", `esp|esp32\w*|esp8266\w*|esphome|sensor`},
		{"tv", `tv|fernseher|chromecast|appletv|firetv|roku|sonos|kodi`},
		{"tablet", `ipad|tablet`},
		{"phone", `iphone|android|pixel|smartphone|handy|phone`},
		{"laptop", `laptop|notebook|macbook|thinkpad`},
		{"mini_pc", `rpi|raspberry|raspberrypi|raspberry ?pi|nuc|mini ?pc`},
		{"desktop", `pc|desktop|workstation|imac|mac ?mini`},
		{"server", `server|srv|proxmox|pve|esxi`},
		{"router", `router|fritz|fritzbox`},
		{"switch", `switch`},
	} {
		out = append(out, namePattern{x[0], regexp.MustCompile(`(?:^|[^\pL])(?:` + x[1] + `)(?:[^\pL]|$)`)})
	}
	return out
}()

// byVendor nennt nur Hersteller, die eine einzige Art von Geräten bauen.
var byVendor = map[string]string{
	"APC": "ups", "Axis": "camera", "Brother": "printer", "Canon": "printer", "Dahua": "camera", "Epson": "printer", "Espressif": "iot",
	"Hikvision": "camera", "Lutron": "smart_home", "Nest": "smart_home", "Netatmo": "smart_home", "Nintendo": "console", "QNAP": "nas",
	"Raspberry Pi": "mini_pc", "Reolink": "camera", "Roku": "tv", "Shelly": "smart_home", "Signify": "smart_home", "Sonos": "tv",
	"Sony PlayStation": "console", "Supermicro": "server", "Synology": "nas", "Tuya": "smart_home",
}

var separators = regexp.MustCompile(`[_.\-]+`)

// deviceType rät die Geräteart. Ohne deutlichen Hinweis bleibt sie leer, das ist besser als falsch.
func deviceType(typeID, name, vendor string, fields map[string]string) string {
	if typeID != "host" && typeID != "device" {
		return ""
	}
	if known := fields[entrytype.DeviceTypeKey]; known != "" {
		return known
	}
	possible := func(kind string) bool {
		return typeID != "host" || kind == "server" || kind == "nas" || kind == "mini_pc"
	}
	text := separators.ReplaceAllString(strings.ToLower(name), " ")
	for _, x := range byName {
		if possible(x.kind) && x.pattern.MatchString(text) {
			return x.kind
		}
	}
	if kind := byVendor[vendor]; kind != "" && possible(kind) {
		return kind
	}
	if typeID == "host" {
		return "server"
	}
	return ""
}
