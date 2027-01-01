# 0015: Kabel, Netzplan und Ausfall

Stand: 2026-12-31, Beta 7

## Kontext
„Verbunden mit“ sagt, dass zwei Geräte zusammenhängen, aber nicht über welchen Port und welches VLAN. Ohne diese Angaben lassen sich weder der Weg vom
Internet noch die Folgen eines ausgefallenen Switches bestimmen.

## Entscheidungen
- **Kabel sind ein eigenes Modul** (`internal/cable`) mit eigener Tabelle, keine erweiterte Beziehung. Eine Beziehung gibt es je Paar und Art nur einmal,
  Kabel nicht. Kosten: ein weiterer Begriff neben „verbunden mit“.
- **Nichts wird geraten.** „Verbunden mit“ erscheint im Plan gestrichelt und wird erst auf Klick zum Kabel. Gibt es ein Kabel, zählt nur dieses.
- **VLANs am Kabel sind Nummern.** Den Namen liefert der Netzwerk-Eintrag mit dieser ID.
- **Das Internet ist ein Gerät** mit der Geräteart „Internetanschluss“, kein eigener Typ.
- **Weg, Ausfall und Startreihenfolge berechnet der Server,** damit Rechte an einer Stelle geprüft werden.
- **Drei Ergebnisse statt zwei:** Neben „getrennt“ und „noch verbunden“ gibt es „unklar“, wenn VLAN-Angaben oder Zugriffsrechte fehlen.
- **Der Netzplan ist SVG mit eigener Anordnung,** nicht sigma wie im Plan vorgesehen. sigma zeichnet Punkte und Linien, der Plan braucht Karten mit Text,
  abgewinkelte Leitungen und Bedienung per Tastatur. Breite Ebenen brechen in Zeilen um. Alternative: `elkjs`, verworfen wegen Größe.

## Folgen und Offenes
- Schema 10 kommt mit zwei Tabellen. Beta 6 lehnt die Datenbank danach ab.
- 1.000 Geräte, 1.478 Kabel und 9.000 weitere Einträge (SQLite, Median): Plan 33 ms, Weg 27 ms, Ausfall 95 ms, Startreihenfolge 47 ms. Der Plan steht
  im Browser nach 1,4 s.
- Bei sehr vielen Querverbindungen wird der Plan dicht. Dann helfen Auswahl, VLAN-Filter und die Liste.
- Was vom Netz getrennt ist, wird nicht weiter über „hängt ab von“ verfolgt.
- Läuft ein Eintrag auf mehreren Hosts, zählt für den Weg der erste verkabelte.
- Der Weg folgt der Verkabelung. Firewall-Regeln kennt Racklore nicht.
