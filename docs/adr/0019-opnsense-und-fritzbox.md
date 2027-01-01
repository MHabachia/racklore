# 0019: OPNsense und FRITZ!Box als Quellen

Stand: 2026-12-31, Beta 11

## Kontext
Was weder Proxmox noch UniFi noch Docker kennt, musste man von Hand eintragen. Router und Firewall sehen fast alle Geräte, wissen aber nur Adresse und
Namen, und ihre Zugänge sind heikel.

## Entscheidungen
- **Arten von Quellen stehen an einer Stelle** (`internal/discovery/kinds.go`). Die Datenbank prüft sie nicht mehr (Schema 12). In SQLite wird dafür nur
  die Spalte ersetzt: Die Tabelle neu anzulegen, hätte über die Verweise alle Funde gelöscht.
- **Router ergänzen, sie bestimmen nicht.** Geräte aus ARP und Geräteliste gelten als geraten, jede genauere Quelle geht vor. Bei Netzen steht OPNsense vor
  Proxmox, aber hinter UniFi.
- **OPNsense liest ab Werk kein DHCP.** Das Recht dafür erlaubt auch Änderungen am Dienst. Fehlt das Recht für Netze oder Namen, liest Racklore den Rest
  und sagt, was fehlt.
- **Netze mit Gateway sind keine eigenen.** Dahinter liegt der Anbieter oder ein anderer Router.
- **FRITZ!Box nur über HTTPS** mit bestätigtem Fingerabdruck. Der genannte Pfad zur Geräteliste darf nicht zu einem anderen Server führen.
- **HTTP-Digest selbst geschrieben** (`digest.go`), geprüft mit den Beispielen aus RFC 7616. Ein Paket dafür wäre mehr Risiko als die 60 Zeilen.
- **Zufällige MACs** bleiben für den Abgleich erhalten, weil auch VMs sie haben können. Allein werden solche Geräte nie vorgeschlagen.
- **pfSense, SNMP und SSH nicht:** pfSense braucht ein inoffizielles Zusatzpaket auf der Firewall, für SNMP fehlte ein Testgerät. Ein SSH-Zugang öffnet
  meist eine ganze Shell und wäre bei einem Einbruch in Racklore zu gefährlich.

## Folgen und Offenes
- Zurück zu Beta 10 geht es nur über ein Backup.
- Die Antworten von OPNsense stammen aus dem Quelltext von 26.7.11, die der FRITZ!Box aus der Dokumentation des Herstellers. An einer echten FRITZ!Box ließ sich die Geräteliste am 2027-01-01 vollständig abrufen, allerdings mit einem Administratorkonto. Ob das Recht für Anrufe genügt, ist dort noch nicht geprüft. Für OPNsense fehlt ein solcher Test.
- Welcher LAN-Port zu einem Gerät gehört, meldet die FRITZ!Box. Racklore nutzt es nicht, denn dahinter kann ein Switch hängen.
