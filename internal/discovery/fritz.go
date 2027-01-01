package discovery

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"racklore/internal/entrytype"
	"racklore/internal/network"
	"racklore/internal/problem"
)

const (
	fritzPort     = "49443" // TR-064 über HTTPS
	fritzMinMajor = 7
	fritzHosts    = "/upnp/control/hosts"
	fritzList     = "urn:dslforum-org:service:Hosts:1#X_AVM-DE_GetHostListPath"
	fritzEnvelope = `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" ` +
		`s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:X_AVM-DE_GetHostListPath xmlns:u="urn:dslforum-org:service:Hosts:1"/></s:Body></s:Envelope>`
)

type fritzHost struct {
	IP     string `xml:"IPAddress"`
	MAC    string `xml:"MACAddress"`
	Active string `xml:"Active"`
	Name   string `xml:"HostName"`
	Type   string `xml:"InterfaceType"` // Ethernet, HomePlug, 802.11 oder leer
	Guest  string `xml:"X_AVM-DE_Guest"`
	VPN    string `xml:"X_AVM-DE_VPN"`
	Model  string `xml:"X_AVM-DE_Model"` // nur FRITZ!-Geräte
}

// cleanFritzConfig ergänzt den Port, denn unter der üblichen Adresse der Box antwortet nur die Oberfläche.
func cleanFritzConfig(in Config, out *Config, bad *problem.Validation) {
	cleanUser(in, out, bad)
	cleanClients(in, out, bad)
	for i, raw := range out.URLs {
		if u, err := url.Parse(raw); err == nil && u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), fritzPort)
			out.URLs[i] = u.String()
		}
	}
}

// readFritz liest über TR-064 die Liste der Geräte im Heimnetz.
func readFritz(ctx context.Context, c *conn, cfg Config) (*snapshot, error) {
	var about struct {
		Name    string `xml:"device>friendlyName"`
		Model   string `xml:"device>modelName"`
		Version string `xml:"device>systemVersion>Display"`
	}
	if err := c.getXML(ctx, "/tr64desc.xml", &about); err != nil {
		return nil, err
	}
	if about.Model == "" {
		return nil, errFormat
	}
	version, major := fritzVersion(cmp.Or(about.Version, about.Name))
	if version != "" && major < fritzMinMajor {
		return nil, errTooOld
	}
	path, err := fritzListPath(ctx, c)
	if err != nil {
		return nil, err
	}
	var list struct {
		XMLName xml.Name    `xml:"List"`
		Items   []fritzHost `xml:"Item"`
	}
	if err := c.getXML(ctx, path, &list); err != nil {
		return nil, err
	}

	snap := &snapshot{version: version}
	box := Object{Ref: "box", Kind: "device", Name: about.Model, Online: true,
		Fields: map[string]string{"model": about.Model, entrytype.DeviceTypeKey: "router"}, NICs: []network.Interface{}}
	if u, err := url.Parse(c.base); err == nil {
		if ip := privateIP(u.Hostname()); len(ip) > 0 {
			box.NICs = append(box.NICs, network.Interface{Addresses: ip})
		}
	}
	snap.objects = append(snap.objects, box)
	n := newNeighbours()
	unreadable := 0
	for _, h := range list.Items {
		wired := h.Type == "Ethernet" || h.Type == "HomePlug"
		// Bei getrennten Geräten fehlt die Anschlussart. Gäste und VPN gehören nicht zum Homelab.
		if h.Active != "1" || h.Guest == "1" || h.VPN == "1" || cfg.Clients == ClientsNone || cfg.Clients == ClientsWired && !wired {
			continue
		}
		if !n.add(h.MAC, h.IP, h.Name, h.Model) {
			unreadable++
		}
	}
	snap.hint("unreadable", unreadable)
	snap.objects = append(snap.objects, n.list...)
	return snap, nil
}

var fritzRelease = regexp.MustCompile(`(?:^|\s|\.)(\d{1,2})\.(\d{2})\s*$`)

// fritzVersion liest "154.08.02" ebenso wie "FRITZ!Box 7590 154.08.02". Die erste Zahl steht für das Modell.
func fritzVersion(raw string) (version string, major int) {
	m := fritzRelease.FindStringSubmatch(raw)
	if m == nil {
		return "", 0
	}
	major, _ = strconv.Atoi(m[1])
	return strconv.Itoa(major) + "." + m[2], major
}

// fritzListPath fragt, wo die Geräteliste liegt. Der Pfad enthält eine Sitzung und gilt nur kurz.
func fritzListPath(ctx context.Context, c *conn) (string, error) {
	header := http.Header{"Content-Type": {`text/xml; charset="utf-8"`}, "Soapaction": {`"` + fritzList + `"`}}
	first, err := c.send(ctx, http.MethodPost, fritzHosts, fritzEnvelope, header)
	if err != nil {
		return "", err
	}
	answer := first
	if first.code == http.StatusUnauthorized {
		authorization, err := c.login.answer(first.header.Values("WWW-Authenticate"), http.MethodPost, fritzHosts, "")
		if err != nil {
			return "", err
		}
		header.Set("Authorization", authorization)
		if answer, err = c.send(ctx, http.MethodPost, fritzHosts, fritzEnvelope, header); err != nil {
			return "", err
		}
	}
	if answer.code != http.StatusOK {
		if bytes.Contains(answer.body, []byte("<errorCode>606</errorCode>")) { // angemeldet, aber ohne das Recht
			return "", errDenied
		}
		return "", status{answer.code, fritzHosts}
	}
	var out struct {
		Path string `xml:"Body>X_AVM-DE_GetHostListPathResponse>NewX_AVM-DE_HostListPath"`
	}
	if xml.Unmarshal(answer.body, &out) != nil {
		return "", errFormat
	}
	path := strings.TrimSpace(out.Path)
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(path, "/") {
		return "", errFormat
	}
	return path, nil
}
