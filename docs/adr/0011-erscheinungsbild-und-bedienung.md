# 0011: Erscheinungsbild und schnelle Bedienung

Stand: 2026-12-29, Beta 3

## Kontext
Die Oberfläche wirkte beliebig, und kleine Änderungen brauchten zu viele Klicks. API und Datenbank sollten dafür nicht wachsen.

## Entscheidungen
- **Ein Zeichen überall:** ein R aus Rack-Einschüben. Quelle ist `web/static/favicon.svg`, ICO und PNG erzeugt `web/scripts/icons.ts`.
- **Farbe nach Gruppe:** Rechnen, Netz, Speicher, Dokumentation. Sie folgt aus dem Symbol, eine Spalte in der Datenbank ist nicht nötig.
  Grün, Orange und Rot bleiben dem Status vorbehalten, Gelb der Marke.
- **Mehrfachänderung über die vorhandene API,** ein Aufruf je Eintrag, höchstens vier zugleich. Preis: Sie ist nicht unteilbar. Gescheiterte
  Einträge werden genannt und bleiben ausgewählt. Ein Sammelaufruf wäre sauberer, aber eine weitere Schnittstelle mit eigener Rechteprüfung.
- **Direktbearbeitung speichert den ganzen Eintrag** mit seiner Fassungsnummer. Bei einem Konflikt zeigt sie den aktuellen Stand und speichert nichts.
  Schlagworte in der Mehrfachänderung versuchen es einmal neu, weil Hinzufügen und Entfernen auf jedem Stand sinnvoll sind.
- **Übersicht aus dem vorhandenen Graphen.** Zuordnung und Reihenfolge rechnet der Browser (`web/src/lib/carriers.ts`).
- **Browser-Tests** mit Playwright und axe gegen das fertige Image, nicht gegen einen Entwicklungsserver. So sind CSP und Auslieferung mitgeprüft.

## Folgen und Offenes
- Bei 10.000 Einträgen steht die Übersicht nach etwa 0,9 s, die Tabelle nach 0,3 s (gemessen auf einem Mac im Container, ohne Netzwerkverzögerung).
- Einträge mit zwei Trägern erscheinen bei beiden. Kreise in „läuft auf“ haben keinen Träger und fehlen in der Übersicht.
- axe findet nur einen Teil der Hürden. Eine Prüfung mit Screenreader steht aus.
