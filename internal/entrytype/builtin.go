package entrytype

// DeviceTypeKey ist das Feld für die Geräteart. Sie bestimmt das Symbol, solange der Eintrag kein eigenes hat.
const DeviceTypeKey = "device_type"

// Kein Wert darf Teil eines anderen sein, denn der Feldfilter sucht nach Teilen.
var deviceTypes = []string{"router", "firewall", "modem", "switch", "access_point", "server", "nas", "mini_pc", "ups", "desktop",
	"laptop", "phone", "tablet", "printer", "camera", "smart_home", "iot", "tv", "console", "internet"}

// Builtins sind die mitgelieferten Typen. Namen und Beschriftungen übersetzt die
// Oberfläche anhand von ID und Schlüssel; die Werte hier dienen API-Nutzern.
func Builtins() []Type {
	f := func(key, label string, kind Kind, options ...string) Field {
		if options == nil {
			options = []string{}
		}
		return Field{Key: key, Label: label, Kind: kind, Options: options}
	}
	var (
		os     = f("os", "Operating system", KindText)
		cpu    = f("cpu", "CPU", KindText)
		ram    = f("ram", "RAM", KindSize)
		disk   = f("disk", "Disk", KindSize)
		url    = f("url", "URL", KindURL)
		model  = f("model", "Model", KindText)
		sn     = f("serial", "Serial number", KindText)
		nics   = f("interfaces", "Interfaces", KindInterfaces)
		ports  = f("ports", "Ports", KindPorts)
		device = f(DeviceTypeKey, "Device type", KindSelect, deviceTypes...)
	)
	types := []Type{
		{ID: "note", Name: "Note", Category: CategoryDoc, Icon: "note"},
		{ID: "guide", Name: "Guide", Category: CategoryDoc, Icon: "guide"},
		{ID: "runbook", Name: "Runbook", Category: CategoryDoc, Icon: "runbook"},
		{ID: "incident", Name: "Incident report", Category: CategoryDoc, Icon: "incident", Fields: []Field{
			f("severity", "Severity", KindSelect, "low", "medium", "high", "critical"),
			f("started_at", "Started", KindDate), f("resolved_at", "Resolved", KindDate)}},
		{ID: "host", Name: "Host", Category: CategoryInfra, Icon: "host",
			Fields: []Field{device, nics, os, cpu, ram, disk, model, sn, url, ports}},
		{ID: "vm", Name: "VM", Category: CategoryInfra, Icon: "vm",
			Fields: []Field{nics, os, cpu, ram, disk, url, ports}},
		{ID: "lxc", Name: "LXC", Category: CategoryInfra, Icon: "lxc",
			Fields: []Field{nics, os, cpu, ram, disk, url, ports}},
		{ID: "container", Name: "Container", Category: CategoryInfra, Icon: "container",
			Fields: []Field{f("image", "Image", KindText), ports, nics, url, f("path", "Path", KindText)}},
		{ID: "service", Name: "Service", Category: CategoryInfra, Icon: "service",
			Fields: []Field{url, ports, f("version", "Version", KindText)}},
		{ID: "network", Name: "Network / VLAN", Category: CategoryInfra, Icon: "network",
			Fields: []Field{f("vlan_id", "VLAN ID", KindNumber), f("cidr", "Subnet", KindCIDR),
				f("gateway", "Gateway", KindIP), f("dhcp_range", "DHCP range", KindText)}},
		{ID: "device", Name: "Device", Category: CategoryInfra, Icon: "device",
			Fields: []Field{device, nics, model, sn, url, ports}},
		{ID: "storage", Name: "Storage", Category: CategoryInfra, Icon: "storage",
			Fields: []Field{f("capacity", "Capacity", KindSize), f("filesystem", "File system", KindText),
				f("path", "Path", KindText), url}},
		{ID: "domain", Name: "Domain", Category: CategoryInfra, Icon: "domain",
			Fields: []Field{f("registrar", "Registrar", KindText), f("dns_provider", "DNS provider", KindText),
				f("expires_at", "Expires", KindDate), url}},
		{ID: "rack", Name: "Rack", Category: CategoryInfra, Icon: "rack",
			Fields: []Field{f("units", "Rack units", KindNumber), f("location", "Location", KindText)}},
	}
	for i := range types {
		types[i].Builtin = true
		fields := make([]Field, len(types[i].Fields))
		for j, field := range types[i].Fields {
			field.ID = types[i].ID + "." + field.Key
			fields[j] = field
		}
		types[i].Fields = fields
	}
	return types
}
