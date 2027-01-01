# Handbuch

## Erste Schritte
Nach der Einrichtung zeigt die Übersicht Administratoren eine Karte mit fünf Punkten. Die Reihenfolge ist egal, und die Haken setzt Racklore selbst,
sobald etwas erledigt ist. „Ausblenden“ gilt für alle Administratoren, über Strg+K und „Erste Schritte“ kommt die Karte zurück.

![Karte „Erste Schritte“ nach der Einrichtung](bilder/erste-schritte.jpg)

**Heimnetz freigeben:** Interne Adressen sind ab Werk gesperrt. Scheitert eine Quelle, ein Check oder eine Testmeldung daran, zeigt Racklore die passende
Zeile für `racklore.env`. Das vorgeschlagene Netz ist aus der Adresse geraten, prüfe es vor dem Übernehmen.

## Schnell ans Ziel
**Strg+K** (Mac: ⌘K) öffnet die Befehlspalette. Sie findet Titel sofort und nach kurzem Warten auch IPs, Felder, Text und Dateien. Darunter stehen
Befehle wie „Eintrag anlegen“. **?** zeigt alle Tastenkürzel, dort lassen sich Kürzel aus einzelnen Tasten auch abschalten.

| Taste | Wirkung |
|---|---|
| `n` / `N` | Eintrag / Ordner anlegen |
| `e`, `v`, `]` | Eintrag bearbeiten, Verlauf, Eigenschaften ein- und ausblenden |
| `/` | Suche |
| `g` dann `o` `v` `m` `w` `c` `n` `f` | Übersicht, Ansichten, Karte, Netzplan, Prüfungen, Gefunden, Dateien |
| `b`, `[` | in den Baum springen, Navigation ein- und ausblenden |

**Im Netzplan**, auf dem Mac mit ⌘ statt Strg:

| Taste | Wirkung |
|---|---|
| Ziehen auf der freien Fläche, `Strg+A` | markieren, alles auswählen |
| Umschalt+Klick, Umschalt+Ziehen | zur Auswahl dazunehmen |
| Mausrad, Leertaste+Ziehen, mittlere Maustaste | Ansicht verschieben |
| `Strg`+Mausrad | zoomen |
| Pfeiltasten, mit `Alt` | Auswahl verschieben, in kleinen Schritten |
| `Strg+Z`, `Strg+Umschalt+Z` | Anordnung zurücknehmen, wiederholen |
| `Esc` | Auswahl aufheben |

## Einträge und Beziehungen
Jeder Eintrag hat rechts Eigenschaften und in der Mitte Reiter für Seite, Beziehungen, Dateien und Verlauf. Verweise schreibst du mit `[[`. Wichtigste Beziehung ist **„läuft auf“**:
Aus ihr entstehen die Übersicht mit Hosts und ihren Gästen, „Was fällt aus?“ und die Warnung vor doppelten Ports.

**Schnell ändern:** In der Tabelle unter „Ansichten“ öffnet ein Klick auf Status, IP-Adresse oder Schlagworte ein kleines Fenster dafür. Dasselbe
geht am Eintrag selbst. Hat jemand den Eintrag inzwischen geändert, wird nichts überschrieben, und du siehst den aktuellen Stand.

**Symbole und Geräteart:** Ein Klick auf das Symbol im Kopf eines Eintrags öffnet die Auswahl mit Suche. „Vorgabe des Eintrags“ setzt es zurück.
Bei Geräten und Hosts gibt es außerdem das Feld „Geräteart“, zum Beispiel Router, Firewall, Modem oder Switch. Ein eigenes Symbol geht vor, sonst
zählt die Geräteart, sonst der Typ. Nach der Geräteart filterst du unter „Ansichten“, sobald dort als Typ Gerät oder Host gewählt ist.

![Symbolauswahl am Eintrag einer Firewall](bilder/symbole.jpg)

**Mehrere auf einmal:** Zeilen links ankreuzen, mit Umschalt einen ganzen Bereich. Unten erscheint eine Leiste zum Setzen von Status, Schlagworten,
Symbol und Geräteart, zum Verschieben und Löschen. Was nicht klappt, wird genannt und bleibt ausgewählt.

**Rückgängig:** Nach Löschen, Verschieben, Statuswechsel, geänderten Schlagworten, Symbolen und Gerätearten und dem Entfernen einer Beziehung, eines Kabels oder einer Reservierung erscheint unten rechts zehn
Sekunden lang ein Knopf, auch bei mehreren Einträgen. Danach geht es noch über Strg+K mit „Letzte Aktion rückgängig“, bis zur nächsten Änderung oder
zum Neuladen. Hat inzwischen jemand anderes denselben Wert geändert, bleibt dessen Stand, und der Eintrag wird genannt.

![Knopf „Rückgängig“ unten rechts, nachdem zwei Einträge gelöscht wurden](bilder/rueckgaengig.jpg)

**Duplizieren:** im Menü „…“ eines Eintrags. Übernommen werden Felder, Schlagworte, Ports, Seite und „läuft auf“. IP- und MAC-Adressen sowie die
Seriennummer bleiben leer. Kommentare, Dateien, Checks und eigene Rechte gehören nicht zur Kopie.

## Kabel und Netzplan
**Kabel** trägst du am Eintrag unter „Beziehungen“ ein oder direkt im Netzplan. Pflicht sind nur die beiden Geräte. Mit Port und VLAN werden Weg und
Ausfall genauer: „ohne Tag“ ist das eine VLAN, das ein Gerät ohne eigene Einstellung bekommt, „mit Tag“ sind weitere, zum Beispiel `20, 30-32`.

![Kabel eines Switches mit Ports und VLANs](bilder/kabel.jpg)

**Netzplan:** auf der Karte oben umschalten. Damit er vom Internet aus zeichnet, lege ein Gerät mit der Geräteart „Internetanschluss“ an und
verbinde es mit Modem oder Router.
- **Verbinden mit der Maus:** Fahr über ein Gerät und zieh vom Punkt an seinem rechten Rand eine Linie auf ein anderes. Dann wählst du Kabel oder
  Beziehung. Ziehst du am Gerät selbst, verschiebst du es. Esc bricht ab.
- **Rechtsklick** auf ein Gerät, eine Verbindung oder die freie Fläche öffnet ein Menü, auf dem Handy langes Drücken, mit der Tastatur
  Umschalt+F10. Arten wie „hängt ab von“ zeichnet der Netzplan nicht, sie stehen danach am Eintrag und auf der Karte.

![Menü eines Geräts im Netzplan](bilder/netzplan-menue.jpg)

- **Form je Geräteart:** Router haben Antennen, die Firewall ist eine Mauer, Switches zeigen ihre belegten Ports, Endgeräte sind klein und rund. Die Form
  folgt dem Feld „Geräteart“. Fehlt es, steht das Gerät als Endgerät da. Rechts markierst du alle ohne Geräteart auf einmal und setzt sie gemeinsam.
- **Linien:** durchgezogen ist ein LAN-Kabel, gepunktet WLAN, gestrichelt unbekannt. Die Farbe steht für das VLAN, mehrere VLANs laufen als Streifen
  nebeneinander. Grau heißt: kein VLAN bekannt. „Als Kabel eintragen“ macht aus einer gefundenen Verbindung ein Kabel mit Port.
- **Automatisch gefundene Verbindungen:** LAN oder WLAN steht in der Notiz der Quelle. Das VLAN leitet der Plan aus der IP-Adresse des Endgeräts ab, wenn
  das Netz in Racklore angelegt ist und eine VLAN-Nummer hat. In den Einzelheiten steht dann „Vermutlich“. An deinen eigenen Kabeln ergänzt er nichts.
- **Legende rechts:** Ein Klick auf ein VLAN oder eine Verbindungsart hebt sie hervor, ein Klick auf eine Geräteart blendet sie ab.
- VMs und Container sind eingeklappt und stehen als Lämpchen mit ihrem Status am Host. Ein Klick darauf zeigt sie einzeln.
- **Ansicht verschieben:** Mausrad, zwei Finger auf dem Trackpad, Leertaste gedrückt halten und ziehen oder das Werkzeug mit der Hand. Ist nicht alles im Bild,
  zeigt unten rechts eine kleine Übersicht den Ausschnitt.
- Hängen 25 oder mehr Endgeräte nur an einem Gerät, zum Beispiel an der FRITZ!Box, steht dort „40 Geräte“. Ein Klick zeigt sie einzeln.
- **Verschieben:** Geräte rasten am Raster ein, mit Alt nicht. Die Anordnung sichert sich selbst und gilt nur für dein Konto. Ein Scan ändert sie nicht.
  Die Pfeile unten nehmen Schritte zurück, auch „Neu anordnen“, bis du den Plan verlässt.
- **Mehrere auf einmal:** Zieh auf der freien Fläche einen Rahmen. Umschalt+Klick nimmt einzelne dazu. Mit dem Finger schaltest du erst auf „Auswählen“.
  Ziehst du danach eines der markierten Geräte, wandern alle mit. In der Leiste oben, auf dem Handy unten, kannst du sie ausrichten und verteilen, Status, Schlagworte, Symbol, Geräteart oder Ordner setzen oder alle mit einem Switch verbinden.
- **Bearbeiten:** Klick auf ein Gerät zeigt rechts Name, Status, IP-Adressen, Schlagworte, Symbol und Geräteart zum Ändern.
- **Neues Gerät:** Rechtsklick auf die freie Fläche. Es entsteht ein normaler Eintrag an dieser Stelle.

![Mehrere Geräte im Netzplan ausgewählt](bilder/netzplan-auswahl.jpg)

![Netzplan mit dem Weg vom Internet zum NAS](bilder/netzplan.jpg)

**Weg vom Internet:** steht am Eintrag und im Plan. „Vermutlich“ heißt, dass unterwegs VLAN-Angaben fehlen. Der Weg zeigt die Verkabelung, nicht
was eine Firewall erlaubt.

**„Was fällt aus?“** unterscheidet, was mit ausfällt, was nur vom Netz getrennt ist und was unklar bleibt. Zweite Wege zählen mit. Im Menü eines
Kabels spielst du den Ausfall nur dieses Kabels durch. Das Ergebnis ist so gut wie die eingetragenen Kabel.

**Startreihenfolge:** über die Übersicht. Netz, Speicher, Hosts, VMs, Container; „hängt ab von“ geht vor. Warten Einträge aufeinander, werden sie
genannt. Druck sie aus, denn nach einem Stromausfall läuft auch Racklore nicht.

**Adressen reservieren:** unter „Ansichten → Netze“. „Nächste freie“ überspringt reservierte Adressen.

## Notfall-Handbuch
Steht dein Homelab, steht auch Racklore. Drucke deshalb vorher das Handbuch: auf der Übersicht „Notfall-Handbuch“ öffnen, Kapitel wählen, dann
„Drucken“. Für eine PDF-Datei wählst du im Druckdialog „Als PDF speichern“. Als Markdown ersetzt die Kabelliste den gezeichneten Netzplan.

![Notfall-Handbuch mit Kapitelauswahl und Netzplan](bilder/handbuch.jpg)

- **Anleitungen:** Alle Einträge vom Typ „Runbook“ stehen im Volltext darin. Mit einem Schlagwort nimmst du weitere Einträge dazu.
- **Verborgenes:** Das Handbuch enthält nur, was du sehen darfst. Fehlt deshalb etwas, steht es oben. Am besten druckt es jemand mit vollem Zugriff.
- **Vertraulich:** Der Ausdruck zeigt den Aufbau deines Netzes. Vermutet Racklore Passwörter in einer Anleitung, warnt die Seite vor dem Drucken.
- **Aktuell halten:** Oben steht das Datum. Drucke nach größeren Umbauten neu, jedes Kapitel beginnt auf einer eigenen Seite.

## Tabelle als CSV
Unter „Ansichten → Tabelle“ filtern, dann „CSV“. Die Datei enthält alle Treffer, nicht nur die geladenen Zeilen. Filterst du auf einen Typ, kommen
dessen Felder dazu. Ein deutsches Excel erwartet das Semikolon. Zellen, die Excel als Formel lesen würde, beginnen mit einem Hochkomma.
Hast du über „Spalten“ eine Auswahl getroffen, enthält die Datei genau diese, sonst alle.

**Spalten:** „Spalten“ blendet einzelne ein und aus. „Ansicht speichern“ merkt sich die Auswahl, „Vorgabe“ hebt sie auf. Ein Wechsel des Typs setzt
sie zurück. Auf dem Handy steht jede Zeile als Block mit denselben Spalten untereinander.

## Docker Compose einlesen
Unter „Import und Export“ die Datei wählen oder einfügen, dazu den Host, auf dem sie läuft. Vor dem Start siehst du jeden geplanten Eintrag.
- Volumes und Netzwerke heißen wie bei Docker, also mit dem Projektnamen davor.
- Externe Netze und Volumes werden mit einem vorhandenen Eintrag gleichen Namens verknüpft.
- Von Umgebungsvariablen kommen nur die Namen mit. Variablen ohne Wert bleiben als `${NAME}` stehen.
- Ein zweiter Import derselben Datei aktualisiert nichts, sondern legt neue Einträge an.

## Automatisch gefunden
Verbindest du unter „Verwaltung → Quellen“ Proxmox, UniFi, Docker, OPNsense oder deine FRITZ!Box, sammelt die Seite „Gefunden“, was dort läuft und noch keinen Eintrag hat.
Beides ist Administratoren vorbehalten. Einrichtung: [Quellen einrichten](erkennung.md).

![Seite „Gefunden“ mit Vorschlägen aus Proxmox, UniFi und Docker](bilder/gefunden.jpg)

- **Übernehmen** legt einen Eintrag an. Steht „Passt zu“ dabei, wird der genannte Eintrag verknüpft und nur ergänzt, was dort leer ist.
  Bei einem einzelnen Fund kannst du Titel, Typ, Geräteart, Ordner oder einen anderen Eintrag wählen.
- **Ignorieren** blendet einen Fund aus. Er kommt nicht wieder, bis du ihn unter „Ignorierte zeigen“ zurückholst.
- **Aktuell halten:** CPU, RAM, Adressen, Ports und Ähnliches folgen der Quelle, solange du sie nicht selbst änderst. Titel, Seite, Schlagworte und
  Status fasst Racklore nach dem Übernehmen nicht mehr an.
- **Abweichungen** zeigen, wo dein Wert und der gefundene auseinandergehen. „Wert übernehmen“ nimmt den gefundenen.
- **Beziehungen** aus den Quellen tragen den Zusatz „automatisch“. Löschst du eine, kommt sie nicht wieder. Hast du selbst einen anderen Host bei
  „läuft auf“ eingetragen, gilt deiner, und der Widerspruch steht auf der Seite. Bei „verbunden mit“ nennt die Notiz, ob ein Gerät per LAN oder WLAN
  angeschlossen ist, soweit UniFi oder die FRITZ!Box es wissen. Schreibst du selbst etwas hinein, bleibt es stehen.
- **Nicht mehr gefunden:** Verschwindet etwas aus allen Quellen, wird es genannt, aber nie gelöscht. Ein gescheiterter Scan zählt nicht.
- **Lösen:** Rechts am Eintrag steht „Automatisch erkannt“. Im Menü dort trennst du ihn von den Quellen; er bleibt, wie er ist.

## Prüfungen
Die Seite „Prüfungen“ sammelt, was Aufmerksamkeit braucht:
- **Konflikte:** IP-Adressen, die mehrere Einträge benutzen, und Ports, die auf derselben Maschine doppelt belegt sind. Ausgemustertes zählt nicht.
- **Kabel und Adressen:** mehrere Kabel im selben Port, eine reservierte Adresse, die schon benutzt wird, und eine von Hand eingetragene Adresse
  im DHCP-Bereich.
- **Gewollte Konflikte:** „Als gewollt markieren“ blendet einen Konflikt aus, zum Beispiel eine absichtlich geteilte IP. Dafür musst du alle
  beteiligten Einträge bearbeiten dürfen. Darunter steht, wie viele ausgeblendet sind; dort zeigst du sie wieder an. Beteiligt sich ein weiterer
  Eintrag, erscheint der Konflikt von selbst wieder.
- **Erreichbarkeit:** richtest du als Administrator rechts am Eintrag ein, per HTTP, TCP oder Ping. Interne Netze müssen in
  `RACKLORE_OUTBOUND_ALLOW` stehen. Nach zwei Fehlschlägen gilt ein Ziel als ausgefallen. Beobachter und die
  unter „Verwaltung → Meldungen“ eingerichteten Ziele erfahren davon, zum Beispiel dein Handy.
- **Verlauf:** Der Eintrag zeigt Verfügbarkeit und Antwortzeit über 90 Tage und die letzten Ausfälle. Ein Ausfall zählt ab dem ersten Fehlschlag, ein
  einzelner Aussetzer gar nicht. Zeiten ohne Messung zählen nicht mit, etwa weil der Check pausierte oder Racklore selbst nicht lief. Steht der Host
  von Racklore, misst also niemand: Ein Monitoring auf einem anderen Gerät ersetzt das nicht. Ein neues Ziel beginnt einen neuen Verlauf.

  ![Verlauf mit Verfügbarkeit, Antwortzeit und letzten Ausfällen am Eintrag](bilder/verlauf.jpg)

- **Zertifikate:** Bei HTTPS-Checks merkt sich Racklore das Ablaufdatum, auch mit „Zertifikat nicht prüfen“. Gewarnt wird einmal, höchstens 14 Tage
  vorher, bei kurzlebigen Zertifikaten im letzten Sechstel ihrer Laufzeit.
- **Vermutete Zugangsdaten:** Beim Bearbeiten ersetzt ein Klick den Wert durch einen Verweis auf deinen Passwortmanager. Ändere das Passwort danach
  auch am Dienst, denn ältere Fassungen der Seite enthalten es noch.
- **Lange nicht geprüft:** Einträge ohne Änderung seit 180 Tagen. „Als geprüft markieren“ setzt die Frist zurück. Den Abstand stellst du je Eintrag ein.

## Backups und Meldungen
Beides liegt unter „Verwaltung“ und ist Administratoren vorbehalten.

**Backups:** Racklore sichert sich ab Werk alle 24 Stunden und behält sieben Stände. Die Seite zeigt den letzten Stand, alle vorhandenen Dateien und
den Zielordner. „Jetzt sichern“ startet sofort eines, zum Beispiel vor einem Update. Scheitert ein Backup, steht das auch auf der Übersicht.
Liegen die Backups auf demselben Datenträger wie die Daten, weist die Seite darauf hin. Anderes Ziel, Einspielen und der getrennt aufzubewahrende
Schlüssel: [README, Backup](../README.md#backup).

![Verwaltung der Backups mit letztem Stand und Dateiliste](bilder/backups.jpg)

**Meldungen:** „Meldung einrichten“ schickt Ereignisse an ntfy, Gotify oder einen Webhook. Für das Handy sind Ausfall, Entwarnung, ablaufendes
Zertifikat und gescheitertes Backup vorausgewählt. „Testen“ schickt eine Probe, „Zustellungen“ zeigt, was ankam und was nicht. Adressen und Token:
[README, Meldungen aufs Handy](../README.md#meldungen-aufs-handy).

![Meldung an Gotify mit ausgewählten Ereignissen](bilder/meldungen.jpg)

## Version und Updates
Im Menü oben rechts öffnet „Über Racklore“ die Info-Seite mit Version, Links, Lizenz und Technik.

Administratoren finden dort „Nach Updates suchen“. Gibt es eine neuere Version, zeigt die Seite den Link zu den Änderungen und die Befehle für Backup
und Update. Wer eine Beta benutzt, bekommt auch Betas angezeigt, sonst nur fertige Versionen. „Täglich automatisch suchen“ ist ab Werk aus.
Eingeschaltet erscheint ein Hinweis auf der Übersicht, sobald es etwas Neues gibt. Installiert wird nie etwas von selbst.

![Info-Seite mit einem gefundenen Update](bilder/info.jpg)

## Rechte
Rechte gelten für einen Ordner und alles darunter, bis ein Unterordner eigene bekommt. Verborgenes taucht nirgends auf, auch nicht in Suche, Karte
oder Konflikten. Deshalb kann eine IP doppelt sein, ohne dass du es siehst.
