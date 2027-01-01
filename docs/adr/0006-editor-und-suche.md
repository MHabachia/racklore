# 0006: Editor, Versionen und Suche

Stand: 2026-12-27, Phase 2

## Kontext
Phase 2 brauchte an einigen Stellen genauere Festlegungen als der Plan.

## Entscheidungen
- **Präsenz ohne Server-Sent Events:** Wer sonst noch bearbeitet, kommt mit der Antwort beim Sichern des Entwurfs, sonst alle 30 Sekunden.
  Das spart offene Verbindungen. Folge: Die Anzeige kann bis zu 30 Sekunden alt sein. Vor Datenverlust schützt weiterhin die Fassungsprüfung.
- **Vorlagen und Bausteine** liegen in einer Tabelle, sind für alle Angemeldeten lesbar und mit Schreibrecht auf der obersten Ebene änderbar.
  Bausteine in Bausteinen werden nicht aufgelöst, das schließt Endlosschleifen aus.
- **Mermaid** wird im Browser zu SVG und als Bild angezeigt. Darin enthaltene Skripte können so nicht laufen.
- **CodeMirror** sitzt in einem Schattenbaum, damit die CSP Inline-Stile weiter verbieten kann.
- **Externe Bilder** in Seiten blockiert die CSP. Das hält die Anwendung offline nutzbar und verrät Lesern keine Zugriffe nach außen.
- **Textausschnitte der Suche** berechnet Go statt FTS5. Bei Logs mit vielen Wiederholungen brauchte `snippet()` allein rund 130 ms je Suche,
  gesamt 450 ms; jetzt sind es 56 ms bei 10.000 Einträgen und 1.000 Dateien.
- **Alle Fassungen** bleiben erhalten. Eine Aufräumregel fehlt noch.

## Zusätzliche Pakete
`@codemirror/autocomplete` und `@lezer/highlight` waren schon als Teile von CodeMirror installiert und sind jetzt ausdrücklich genannt,
ebenso `golang.org/x/text`.
