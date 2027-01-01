# Änderungen

Das Format folgt [Keep a Changelog](https://keepachangelog.com/de/1.1.0/), die Versionen folgen [SemVer](https://semver.org/lang/de/).

## [1.4.0] – 2027-01-01

Das Datenbankschema bleibt bei 13, zurück zu 1.3.0 geht es ohne Backup.

### Neu
- **Netzplan neu gestaltet:** Router, Firewall, Switch, Access Point, Host, NAS und Endgeräte haben je eine eigene Form. Kabel enden in beschrifteten Ports,
  VMs und Container stehen als Lämpchen mit ihrem Status am Host.
- **LAN, WLAN und VLANs auf einen Blick:** durchgezogen, gepunktet oder gestrichelt je Verbindungsart, eine Farbe je VLAN, mehrere VLANs als Streifen
  nebeneinander und ein Schild mit den Nummern. Bei automatisch gefundenen Verbindungen leitet der Plan beides ab und nennt es „vermutlich“.
- **Legende zum Anklicken** für Gerätearten, Verbindungsarten und VLANs. Geräte ohne Geräteart lassen sich dort gemeinsam markieren.
- **Übersichtskarte** unten rechts, sobald nicht alles im Bild ist

### Geändert
- **Ziehen auf der freien Fläche markiert jetzt Geräte,** ohne Umschalttaste. Die Ansicht verschiebst du mit dem Mausrad, zwei Fingern, gedrückter
  Leertaste oder dem Werkzeug „Ansicht verschieben“. Zum Zoomen gehört Strg oder ⌘ zum Mausrad. Mit dem Finger auf dem Handy bleibt alles wie bisher.
- Die Aktionen zur Auswahl stehen in einer Leiste im Plan, auch auf dem Handy.
- Geräte sind unterschiedlich groß. In einer gespeicherten Anordnung können sie sich berühren, „Neu anordnen“ behebt das und lässt sich zurücknehmen.

## [1.3.0] – 2027-01-01

Das Datenbankschema bleibt bei 13, zurück zu 1.2.0 geht es ohne Backup.

### Neu
- **Mehrere Geräte im Netzplan auswählen:** mit Umschalt+Klick, Auswahlrahmen, Strg+A oder dem Knopf „Auswählen“, dann gemeinsam verschieben,
  ausrichten und verteilen
- **Sammelaktionen im Netzplan:** Status, Schlagworte, Symbol, Geräteart, Ordner und Papierkorb, oder alle in einem Schritt mit einem Gerät verbinden
- **Im Netzplan bearbeiten:** Name, Status, IP-Adressen, Schlagworte, Symbol und Geräteart. „Neues Gerät hier“ legt einen Eintrag an.
- **Rückgängig und Wiederholen** für die Anordnung, auch nach „Neu anordnen“

### Geändert
- Die Anordnung im Netzplan sichert sich selbst, der Knopf „Anordnung speichern“ erscheint nur noch nach einem Fehler. Geräte rasten am Raster ein.
- Ab 25 Endgeräten an einem Anschlusspunkt fasst der Plan sie zusammen, damit er lesbar bleibt.
- Neue Geräte stehen bei dem Gerät, an dem sie hängen, auch wenn es verschoben wurde.

## [1.2.0] – 2027-01-01

Das Datenbankschema bleibt bei 13, zurück zu 1.1.0 geht es ohne Backup.

### Neu
- **Im Netzplan mit der Maus verbinden:** vom Punkt am Rand eines Geräts eine Linie zu einem anderen ziehen, dann Kabel oder Beziehung wählen
- **Menü per Rechtsklick** im Netzplan, für Geräte, Verbindungen und die freie Fläche. Es öffnet sich auch über Umschalt+F10 und langes Drücken.
- Gestrichelte Verbindungen lassen sich im Netzplan entfernen, mit „Rückgängig“.

### Behoben
- „Alles zeigen“ schob bei vielen Geräten Karten unter die Knöpfe unten links.

## [1.1.0] – 2027-01-01

Die erste stabile Version. **Das Datenbankschema ändert sich (13):** Zurück zu einer Beta geht es nur über ein Backup von vor dem Update.

### Update von einer Beta
- Wer das Image `:beta` benutzt, bekommt 1.1.0 wie gewohnt mit `docker compose pull`. Für später empfiehlt sich `:1`: Damit kommen alle
  Versionen bis vor 2.0.
- Die Daten bleiben erhalten, das Schema wird beim Start aktualisiert.

### Neu
- **Gewollte Konflikte ausblenden:** am Eintrag und unter „Prüfungen“. Kommt ein weiteres Gerät dazu, erscheint der Konflikt wieder.
- **Beziehungen aus der FRITZ!Box:** Racklore trägt ein, an welcher Box oder welchem Repeater ein Gerät hängt. Repeater erscheinen auch ohne WLAN-Geräte.
- **LAN oder WLAN** steht als Notiz an automatischen Beziehungen aus UniFi und FRITZ!Box.
- **API-Tokens beim Passwortwechsel widerrufen,** auf Wunsch gleich mit
- Images mit den Tags `1`, `1.1` und `latest`
- API: `PUT` und `DELETE /conflicts/{key}/dismissal`, `GET /conflicts?dismissed=true`, `revokeTokens` bei `POST /me/password`

### Sicherheit
- Der Import von Markdown prüft die Rechte, bevor er das Archiv liest, und begrenzt Textmenge und Gleichzeitigkeit. Vorher konnte jeder
  Angemeldete den Server damit auslasten.
- Setzt ein Administrator ein Passwort zurück, enden auch die API-Tokens des Kontos.
- Die Basis-Images sind über Prüfsummen festgelegt.

### Bekannte Grenzen
- Proxmox, UniFi, OPNsense und die Beziehungen der FRITZ!Box sind nur gegen nachgestellte Server geprüft, Docker und die Geräteliste der
  FRITZ!Box mit echten Geräten.
- Eine unabhängige Sicherheitsprüfung gab es nicht.

## [0.1.0-beta.12] – 2027-01-01

Info-Seite und Suche nach Updates. Das Datenbankschema bleibt bei 12, zurück zu Beta 11 geht es ohne Backup.

### Neu
- **„Über Racklore“** im Benutzermenü: Version, Links zu GitHub, Änderungen und Handbuch, Lizenz und Technik
- **Nach Updates suchen:** auf Knopfdruck oder täglich, für Administratoren. Die tägliche Suche ist ab Werk aus. Installiert wird nichts.
- API: `GET /about`, `POST /updates/check` und `PUT /updates`

## [0.1.0-beta.11] – 2026-12-31

Zwei neue Quellen. **Das Datenbankschema ändert sich (12):** Beta 10 startet danach nicht mehr mit dieser Datenbank, zurück geht es nur über ein
Backup von vor dem Update.

### Neu
- **OPNsense als Quelle:** Netze, VLANs und Geräte aus der ARP-Tabelle, auf Wunsch mit Namen aus Kea oder Dnsmasq
- **FRITZ!Box als Quelle:** verbundene Geräte mit Name, IP und MAC, ab FRITZ!OS 7
- Geräte mit zufälliger MAC, wie Handys sie benutzen, schlägt Racklore bei diesen Quellen nicht vor
- API: `opnsense` und `fritzbox` als Art einer Quelle, dazu die Felder `user` und `dhcp`

### Behoben
- Endete ein Scan genau beim Nachladen der Seite „Quellen“, zeigte sie den alten Stand als Ergebnis.

### Bekannte Grenzen
- Beide Quellen sind bisher nur gegen nachgestellte Server geprüft.
- ISC DHCP wird bei OPNsense nicht gelesen.

## [0.1.0-beta.10] – 2026-12-31

Geführter Start und Feinschliff. Das Datenbankschema bleibt bei 11, zurück zu Beta 9 geht es ohne Backup.

### Neu
- **Erste Schritte:** Nach einer neuen Einrichtung führt eine Karte auf der Übersicht durch Netzfreigabe, erste Quelle, Netz, Backup und Meldungen.
  In bestehenden Installationen öffnest du sie über Strg+K.
- API: `GET` und `PUT /getting-started`, nur für Administratoren

### Geändert
- Scheitern Quelle, Check oder Testmeldung an der Netzfreigabe, zeigt Racklore Administratoren die passende Zeile für `racklore.env`.
- Beim Proxmox-Token nennt Racklore den Teil, der fehlt, und nimmt auch die Schreibweise mit `PVEAPIToken=` an.
- Alle Bilder der Doku sind neu und entstehen mit einem Befehl.

## [0.1.0-beta.9] – 2026-12-31

Verlauf der Status-Checks, Zertifikate und Spaltenauswahl. **Das Datenbankschema ändert sich (11):** Beta 8 startet danach nicht mehr mit dieser
Datenbank, zurück geht es nur über ein Backup von vor dem Update.

### Neu
- **Verlauf der Status-Checks:** Verfügbarkeit über 24 Stunden, 7, 30 und 90 Tage, Balken je Tag, Antwortzeit und die letzten Ausfälle am Eintrag
- **Ablaufende Zertifikate:** HTTPS-Checks zeigen das Ablaufdatum und warnen rechtzeitig, auch mit „Zertifikat nicht prüfen“
- **Spaltenauswahl** in der Tabelle, auch für den Ordner. Sie wird mit der Ansicht gespeichert und gilt für den CSV-Export
- **Tabelle auf dem Handy:** jede Zeile als Block statt seitlichem Rollen
- API: `GET /entries/{id}/check/history`, neue Felder bei `/checks`, `columns` bei `/views` und `/entries.csv`

### Geändert
- Neues Ereignis `check.certificate`. Webhooks ohne eingeschränkte Ereignisse erhalten es automatisch. Bei vorhandenen Handy-Meldungen wählst du es
  unter „Verwaltung → Meldungen“ selbst aus, bei neuen ist es vorausgewählt.
- Ein Ausfall zählt ab dem ersten Fehlschlag statt ab der Bestätigung.

### Bekannte Grenzen
- Der Verlauf beginnt mit dem Update. Aufbewahrt werden Stundenwerte, keine einzelnen Messungen.
- Läuft Racklore nicht, wird nicht gemessen.

## [0.1.0-beta.8] – 2026-12-31

Notfall-Handbuch und CSV-Export. Das Datenbankschema bleibt bei 10, zurück zu Beta 7 geht es ohne Backup.

### Neu
- **Notfall-Handbuch:** Startreihenfolge, Netzplan mit Kabelliste, IP-Plan, Geräte, Dienste, Ausfälle und Runbooks in einem Dokument. Kapitel wählbar, Ausgabe über den Druck (auch als PDF) oder als Markdown. Erreichbar von der Übersicht und über Strg+K
- Das Handbuch warnt, wenn enthaltene Texte vermutlich Passwörter zeigen oder dir Einträge verborgen sind. MAC-Adressen und Seriennummern sind abgewählt.
- **CSV-Export** an der Tabelle: alle Treffer des Filters, Trennzeichen wählbar
- API: `GET /handbook` und `GET /entries.csv`

### Bekannte Grenzen
- Das Handbuch als PDF gibt es nur über den Druckdialog des Browsers.
- Außer Betrieb genommene und geplante Einträge fehlen in den Kapiteln Geräte und Dienste.

## [0.1.0-beta.7] – 2026-12-31

Netzplan, Kabel und Ausfall. **Das Datenbankschema ändert sich (10):** Beta 6 startet danach nicht mehr mit dieser Datenbank, zurück geht es nur
über ein Backup von vor dem Update.

### Neu
- **Kabel** mit Port an beiden Enden, VLANs, Medium, Tempo, Beschriftung und Notiz. Ein doppelt belegter Port steht unter „Prüfungen“.
- **Netzplan** auf der Karte, vom Internet über Router und Switches bis zu Hosts und Gästen, gefärbt nach VLAN oder Medium, mit eigener Anordnung, Liste und Export als SVG und PNG
- **Weg vom Internet** am Eintrag und im Plan
- **„Was fällt aus?“** kennt jetzt den Ausfall von Switches, Routern und einzelnen Kabeln und berücksichtigt zweite Wege
- **Startreihenfolge** nach einem Stromausfall, von der Übersicht aus erreichbar und druckbar
- **Adressen reservieren;** „Nächste freie“ überspringt sie. Neue Hinweise bei benutzter Reservierung und fester Adresse im DHCP-Bereich
- Geräteart „Internetanschluss“, Tastenkürzel `g` dann `w` für den Netzplan
- API: `/cables`, `/topology`, `/boot-order`, `/entries/{id}/cables`, `/entries/{id}/path`, `/networks/{id}/reservations`

### Geändert
- API: `effect` bei „Was fällt aus?“ kann neue Werte für „vom Netz getrennt“ und „unklar“ haben. Skripte, die unbekannte Werte ablehnen, müssen angepasst werden.

### Bekannte Grenzen
- UniFi nennt keine Ports. Kabel mit Port trägst du selbst ein.
- Der Weg folgt der Verkabelung, Firewall-Regeln kennt Racklore nicht.
- Was vom Netz getrennt ist, wird nicht weiter über „hängt ab von“ verfolgt.

## [0.1.0-beta.6] – 2026-12-31

Automatische Erkennung aus Proxmox, UniFi und Docker. **Das Datenbankschema ändert sich (9):** Beta 5 startet danach nicht mehr mit dieser
Datenbank, zurück geht es nur über ein Backup von vor dem Update.

### Neu
- **Automatische Erkennung:** Racklore liest Proxmox VE, UniFi und Docker und schlägt Hosts, VMs, Container, Netze, Volumes und Geräte unter „Gefunden“ vor. Angelegt wird erst etwas, wenn du es übernimmst.
- Dasselbe Gerät aus mehreren Quellen erscheint einmal. Vorhandene Einträge werden an MAC, VLAN, IP oder Name erkannt und verknüpft statt doppelt angelegt.
- Übernommene Einträge bleiben aktuell. Was du selbst geändert hast, bleibt stehen; die Abweichung wird angezeigt und lässt sich übernehmen.
- „läuft auf“, „hängt ab von“ und „verbunden mit“ entstehen aus den Quellen und sind als „automatisch“ gekennzeichnet.
- Hinweise auf Widersprüche, verschwundene Geräte und nicht lesbare Quellen, auf Wunsch auch als Meldung aufs Handy
- Compose-Vorlage mit Socket-Proxy für die Docker-Erkennung: `deploy/erkennung`

### Behoben
- Öffnete man die Direktbearbeitung sofort nach dem Schließen erneut, ging sie manchmal gleich wieder zu.

### Bekannte Grenzen
- Proxmox und UniFi sind nur gegen nachgestellte Server geprüft, Docker mit einem echten Host.
- Traefik, Nginx Proxy Manager, verschlüsseltes LDAP und der BookStack-Import sind nicht mit echten Diensten geprüft.
- Backups sind nicht verschlüsselt und liegen ab Werk auf demselben Datenträger wie die Daten.
- Es gibt noch keine unabhängige Sicherheitsprüfung, und die Bedienung mit Screenreader ist nicht geprüft.

## [0.1.0-beta.5] – 2026-12-31

Eigene Symbole und Gerätearten. **Das Datenbankschema ändert sich (8):** Beta 4 startet danach nicht mehr mit dieser Datenbank, zurück geht es nur
über ein Backup von vor dem Update.

### Neu
- Eigenes Symbol für jeden Eintrag, auch für VMs, LXCs und Container: Klick auf das Symbol im Kopf des Eintrags
- Feld „Geräteart“ für Geräte und Hosts, etwa Router, Firewall, Modem, Switch, Access Point oder NAS; es bestimmt das Symbol und lässt sich filtern
- Symbol und Geräteart für mehrere Einträge auf einmal setzen, mit „Rückgängig“
- 23 neue Symbole, dazu eine Suche in der Symbolauswahl
- Symbole auch auf der Karte und in ihrem Export als SVG und PNG
- API: `icon` an Einträgen, `icon` und `deviceType` in Baum und Papierkorb. Fehlt `icon` beim Speichern, bleibt das Symbol unverändert

### Geändert
- Im Filter sind Auswahlfelder jetzt eine Liste statt eines Textfelds
- Punkte auf der Karte sind etwas größer, damit das Symbol hineinpasst

### Behoben
- Nach dem Löschen mehrerer Einträge steht in der Meldung „gelöscht“ statt „geändert“

## [0.1.0-beta.4] – 2026-12-30

Tägliche Backups, Meldungen aufs Handy, „Rückgängig“ und Duplizieren. **Das Datenbankschema ändert sich (7):** Beta 3 startet danach nicht mehr mit
dieser Datenbank, zurück geht es nur über ein Backup von vor dem Update.

### Neu
- Automatische Backups alle 24 Stunden, sieben Stände, nach dem Schreiben geprüft; einstellbar mit `RACKLORE_BACKUP_EVERY`, `RACKLORE_BACKUP_KEEP`
  und `RACKLORE_BACKUP_DIR`. Stand und „Jetzt sichern“ unter „Verwaltung → Backups“, Probleme stehen auf der Übersicht
- Meldungen an ntfy und Gotify, dazu das Ereignis `backup.failed`, auch für Webhooks
- „Rückgängig“ nach Löschen, Verschieben, Statuswechsel, Schlagworten und entfernten Beziehungen, auch bei mehreren Einträgen
- Einträge duplizieren, wahlweise mit Seite und „läuft auf“

### Geändert
- „Webhooks“ heißt in der Verwaltung jetzt „Meldungen“; bestehende Webhooks laufen unverändert weiter
- Backups belegen ab jetzt von selbst Speicherplatz, bis zu sieben Mal die Größe der Daten

## [0.1.0-beta.3] – 2026-12-29

Eigenes Logo, neue Symbole und schnelleres Bearbeiten. Datenbank und API bleiben unverändert.

### Neu
- Übersicht zeigt Hosts mit ihren VMs, LXCs und Containern, aufgebaut aus „läuft auf“; Ausfälle stehen vorn
- Status, IP-Adressen und Schlagworte direkt in der Tabelle und am Eintrag ändern
- Mehrere Einträge auswählen, dann Status oder Schlagworte setzen, verschieben oder in den Papierkorb legen
- Logo, Favicon und Symbole für den Startbildschirm; bei Ausfällen trägt das Tab-Symbol einen roten Punkt
- Zehn weitere Symbole für eigene Typen, etwa Firewall, Kamera und Drucker
- IP-Adressen und URLs in den Eigenschaften lassen sich mit einem Klick kopieren

### Geändert
- Typsymbole in der Farbe ihrer Gruppe; Warnungen sind orange statt gelb
- Filter und Sortierung liegen in Menüs, aktive Filter stehen als Marken daneben
- „Aktiv“ erscheint in Listen nur noch als Leuchte, leere Feldspalten entfallen
- Aktionen zu Rack, Erreichbarkeit und Aktualität stecken in je einem Menü

### Behoben
- `/favicon.ico` lieferte die Startseite statt eines Bildes
- Mehrere Knöpfe und die Kästchen in Checklisten hatten für Screenreader keinen passenden Namen

## [0.1.0-beta.2] – 2026-12-29

Neu gestaltete Oberfläche. Daten und Schnittstellen bleiben unverändert.

### Geändert
- Oberfläche neu gegliedert: vier Hauptbereiche mit Symbolen, darunter der Baum; seltener Gebrauchtes liegt unter „Weitere Bereiche“, Konto, Sprache und Darstellung im Benutzermenü
- Einträge mit Reitern für Seite, Beziehungen, Dateien und Verlauf; Status und Adresse stehen im Kopf
- Die Übersicht zeigt Ausfälle, Konflikte und den Bestand mit einer Leuchte je Eintrag
- Ruhigere Flächen statt Linien, hell und dunkel

## [0.1.0-beta.1] – 2026-12-27

Erste öffentliche Beta.

### Neu
- Ordner und Einträge mit 14 mitgelieferten und beliebigen eigenen Typen
- Visueller Editor und Markdown, Verweise mit Backlinks, Entwürfe, Verlauf mit Vergleich, Vorlagen und Bausteine
- Volltextsuche über Seiten, Felder, Schlagworte und Anhänge, Befehlspalette mit Strg+K
- Dateien mit Vorschau, Versionen und Erkennung am Inhalt, lokal oder in S3
- Beziehungen mit Karte und Auswirkungsanalyse; Tabelle, Kanban, Zeitleiste, Racks und Netze
- Rechte je Ordner und Eintrag, OIDC, LDAP, SAML, zweiter Faktor, API-Tokens, Webhooks, Audit-Log
- Prüfungen: doppelte IPs und Ports, Erreichbarkeit, vermutete Zugangsdaten, lange nicht geprüfte Einträge
- Import aus Docker Compose, Markdown und BookStack; Export als Markdown, HTML, PDF und ZIP
- SQLite oder PostgreSQL ab Version 15, Backup und Wiederherstellung

### Bekannte Grenzen
- Traefik, Nginx Proxy Manager, verschlüsseltes LDAP, Webhooks und der BookStack-Import sind nicht mit echten Diensten geprüft.
- Es gibt keine automatischen Browser-Tests und noch keine unabhängige Sicherheitsprüfung.
- Hinweise erscheinen nur in der Anwendung, nicht per E-Mail.

[0.1.0-beta.8]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.8
[0.1.0-beta.7]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.7
[0.1.0-beta.6]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.6
[0.1.0-beta.5]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.5
[0.1.0-beta.4]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.4
[0.1.0-beta.3]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.3
[0.1.0-beta.2]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.2
[0.1.0-beta.1]: https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.1
