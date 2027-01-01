# Quellen einrichten

Racklore liest Proxmox VE, UniFi, Docker, OPNsense und die FRITZ!Box und schlägt vor, was es findet. Es liest nur und verändert dort nie etwas. Was du danach mit den
Funden machst, steht im [Handbuch](handbuch.md#automatisch-gefunden).

> [!NOTE]
> Docker und die Geräteliste der FRITZ!Box sind mit echten Geräten getestet, die Beziehungen der FRITZ!Box noch nicht. Proxmox, UniFi und OPNsense liefen bisher nur gegen nachgestellte Server. Rückmeldungen sind willkommen.

## Vorher: Netz freigeben
Racklore erreicht interne Adressen nur, wenn du sie erlaubst. Trage die Netze deiner Quellen in die Datei `racklore.env` neben der
`docker-compose.yml` ein, mehrere durch Komma getrennt:

```dotenv
RACKLORE_OUTBOUND_ALLOW=192.168.10.0/24
```

Dann im selben Ordner übernehmen. `docker compose restart` genügt nicht, es liest die Datei nicht neu ein:

```bash
docker compose up -d
```

Fehlt die Freigabe noch, zeigt „Verbindung testen“ die passende Zeile an. Steht die Variable schon in deiner `docker-compose.yml`, ändere sie dort.

Danach: „Verwaltung → Quellen → Quelle einrichten“. „Verbindung testen“ speichert noch nichts. Nach dem Speichern liest Racklore sofort und dann
alle 15 Minuten; den Abstand kannst du ändern. Tokens liegen verschlüsselt in der Datenbank und werden nie wieder angezeigt.

## Proxmox VE
Ausgelegt für Version 9. Bei Version 8 fehlen die IP-Adressen von VMs, denn dort dürfte das Token sie nur mit Schreibrecht abfragen.

**1. Zugang mit Leserecht anlegen**, als `root` in der Shell des Hosts, im Cluster nur auf einem Knoten:

```bash
pveum user add racklore@pve
```

```bash
pveum acl modify / --users racklore@pve --roles PVEAuditor
```

```bash
pveum user token add racklore@pve lesen --privsep 1
```

```bash
pveum acl modify / --tokens 'racklore@pve!lesen' --roles PVEAuditor
```

Der dritte Befehl zeigt den Namen (`full-tokenid`) und das Geheimnis (`value`). Racklore braucht beides, das Geheimnis zeigt Proxmox nur einmal.

**2. Quelle ausfüllen**

| Feld | Eintrag |
|---|---|
| Adressen | `https://192.168.10.5:8006`, im Cluster eine je Zeile. Einzelne Hosts ohne Cluster sind je eine eigene Quelle. |
| API-Token | `racklore@pve!lesen=<value>` |

**3. Zertifikat bestätigen.** Proxmox stellt es selbst aus. Racklore zeigt beim Test den Fingerabdruck. Vergleiche ihn mit dem des Hosts:

```bash
openssl x509 -noout -fingerprint -sha256 -in /etc/pve/local/pve-ssl.pem
```

Mit eigenem Zertifikat heißt die Datei `/etc/pve/local/pveproxy-ssl.pem`. Nach einer Erneuerung musst du neu bestätigen.

**VM ohne IP?** Schalte in ihren Optionen den QEMU Guest Agent ein und installiere in der VM `qemu-guest-agent`.

## UniFi
Nötig ist UniFi Network 10 oder neuer.

1. Lege in UniFi Network unter „Integrations“ einen API-Schlüssel an, je nach Version unter „Settings → Control Plane“. Lässt sich ein Recht wählen,
   genügt Lesen. Sonst kann der Schlüssel womöglich auch ändern. Racklore tut das nie, ein Dieb könnte es: Nimm ihn nur für Racklore.
2. Adresse ist die des Gateways, zum Beispiel `https://192.168.10.1`.
3. Vergleiche den Fingerabdruck mit dem, den dein Browser für dieselbe Adresse zeigt, am besten per Kabel im eigenen Netz.
4. Wähle, welche verbundenen Geräte erscheinen. „Nur per Kabel“ ist vorausgewählt. Mit WLAN kommen auch Handys und Laptops deiner Mitbewohner
   dazu. Gäste, VPN-Zugänge und öffentliche Adressen speichert Racklore nie.

UniFi nennt nur, was gerade verbunden ist, und keinen Port am Switch.

## OPNsense
Ausgelegt für die aktuelle Version 26.7. Racklore liest die Netze und VLANs der Firewall und die Geräte aus ihrer ARP-Tabelle.

**1. Eigenen Benutzer anlegen**, unter „System → Access → Users“, und ihm nur diese Rechte geben:

| Recht | Wofür | Was ein Dieb damit könnte |
|---|---|---|
| `Diagnostics: ARP Table` | Geräte mit IP und MAC, nötig | nur lesen |
| `Status: Interfaces` | Netze und VLANs, empfohlen | auch eine Schnittstelle neu starten |
| `Services: DHCP: Kea(v4)` oder `Services: Dnsmasq DNS/DHCP: Settings` | Namen der Geräte, nur bei Bedarf | auch den DHCP-Dienst ändern |

Dagegen hilft zusätzlich das Recht `System: Deny config write`: Es verbietet dem Benutzer, die Konfiguration zu speichern.

**2. API-Schlüssel erzeugen**, beim selben Benutzer. OPNsense lädt eine Datei mit `key=` und `secret=` herunter, das Geheimnis gibt es nur einmal.

**3. Quelle ausfüllen**

| Feld | Eintrag |
|---|---|
| Adresse | die der Oberfläche, zum Beispiel `https://192.168.10.1` |
| API-Schlüssel, API-Geheimnis | die Werte hinter `key=` und `secret=` |
| Gerätenamen aus DHCP | „Nicht lesen“ ist vorausgewählt. Viele Geräte zeigen dann nur ihre MAC. |

Den Fingerabdruck vergleichst du mit dem, den dein Browser für dieselbe Adresse zeigt. Netze mit Gateway, etwa WAN, schlägt Racklore nicht vor. ISC DHCP
wird nicht gelesen.

## FRITZ!Box
Nötig ist FRITZ!OS 7 oder neuer. Racklore liest über die Schnittstelle TR-064, welche Geräte verbunden sind und woran sie hängen.

1. Erlaube in der Box den Zugriff für Anwendungen, in den Netzwerkeinstellungen des Heimnetzes.
2. Lege einen eigenen Benutzer nur für Racklore an. Laut Hersteller genügt für die Geräteliste das Recht für Anrufe oder das für die Einstellungen
   der Box. Nimm das erste: Mit dem zweiten könnte ein Dieb die Box umstellen.
3. Adresse ist die der Box, zum Beispiel `https://192.168.178.1`. Den Port 49443 ergänzt Racklore, unverschlüsselt verbindet es sich nie.
4. Vergleiche den Fingerabdruck mit dem, den dein Browser für `https://<Adresse der Box>:49443/tr64desc.xml` zeigt.
5. Wähle, welche verbundenen Geräte erscheinen. „Nur per Kabel“ ist vorausgewählt. Repeater und weitere FRITZ!Boxen im Mesh erscheinen immer.

**Beziehungen:** Zwischen übernommenen Geräten entsteht „verbunden mit“, zur Box oder zum Repeater, mit der Art des Anschlusses als Notiz, zum
Beispiel „LAN 2“ oder „WLAN“. Auch die Box selbst muss dafür übernommen sein. Einen einfachen Switch dazwischen sieht die Box nicht: Alles dahinter
erscheint direkt an ihr. Kennt UniFi den Switch, gilt dessen Angabe.

Gäste und VPN-Zugänge speichert Racklore nie.

## Handys mit wechselnder Adresse
Viele Handys benutzen je WLAN eine zufällige MAC. OPNsense und FRITZ!Box melden sie mit, Racklore schlägt sie aber nicht als Eintrag vor.

## Docker
Gib nie den Docker-Socket selbst frei, er bedeutet Root auf dem Host. Dazwischen gehört ein Socket-Proxy, der nur lesende Abfragen durchlässt.

**Racklore läuft auf demselben Host:** Nimm die Vorlage [deploy/erkennung/docker-compose.yml](../deploy/erkennung/docker-compose.yml). In einem
bestehenden Stack ergänzt du daraus den Dienst `socket-proxy`, das Netz `erkennung` samt der Zeile `networks` bei `racklore` und
`172.31.250.2/32` in `RACKLORE_OUTBOUND_ALLOW`.

| Feld | Eintrag |
|---|---|
| Adresse | `http://172.31.250.2:2375` |
| IP des Docker-Hosts | die Adresse der Maschine im Heimnetz, zum Beispiel `192.168.10.20`. Daran erkennt Racklore, auf welcher VM die Container laufen. |

**Anderer Docker-Host:** Der Proxy hat keine Anmeldung. Wer ihn erreicht, sieht alle Container. Veröffentliche seinen Port deshalb nur, wenn eine
Firewall ausschließlich Racklore durchlässt.

## Wenn etwas nicht klappt

| Meldung | Lösung |
|---|---|
| Ziel nicht freigegeben | angezeigte Zeile in `racklore.env` übernehmen, dann `docker compose up -d` |
| Das ist nur das Geheimnis | Name und Geheimnis mit `=` verbinden: `racklore@pve!lesen=<value>` |
| Die Anmeldung wird abgelehnt | Token oder Benutzer und Passwort neu eingeben, Schreibweise prüfen |
| Dem Zugang fehlen Rechte | bei OPNsense `Diagnostics: ARP Table`, bei der FRITZ!Box Schritt 2 prüfen |
| Keine VMs oder Container sichtbar | den vierten Befehl für Proxmox wiederholen |
| Zertifikat nicht vertrauenswürdig | erneuert oder ein anderer Server: neu testen und vergleichen |
| Dieses UniFi hat mehrere Standorte | Namen des Standorts eintragen, je Standort eine Quelle |

## Zugang wieder entfernen
Quelle in Racklore löschen, übernommene Einträge bleiben. In Proxmox:

```bash
pveum user delete racklore@pve
```

In UniFi löschst du den API-Schlüssel, in OPNsense und auf der FRITZ!Box den Benutzer.
