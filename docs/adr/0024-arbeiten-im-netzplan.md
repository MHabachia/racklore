# 0024: Arbeiten im Netzplan

Stand: 2027-01-01. Status: angenommen. Ergänzt 0023. Die Auswahl mit Umschalt ersetzt 0025.

## Kontext
Der Netzplan soll sich bedienen lassen wie ein Zeichenprogramm. Geräte und Verbindungen kommen aber aus Einträgen und Quellen, und das soll so bleiben.

## Entscheidungen
- **Keine freien Formen:** Jede Karte ist ein Eintrag, auch „Neues Gerät hier“ legt einen an. Gezeichnete Geräte ohne Eintrag wären beim nächsten Scan falsch.
- **Die Anordnung sichert sich selbst.** Ein vergessener Klick auf „Speichern“ kostet sonst die Arbeit. Kosten: Bei zwei offenen Fenstern gilt der letzte Stand.
- **Ab der ersten Bewegung steht alles fest,** sonst rückte beim Verschieben einer Karte der Rest nach. Was später dazukommt, steht bei seinem
  übergeordneten Gerät und rückt nach unten, bis es nichts verdeckt.
- **Rückgängig getrennt:** Strg+Z betrifft nur die Anordnung, im Browser und bis zum Verlassen der Seite. Änderungen an Einträgen nimmt wie bisher die
  Meldung unten zurück. Ein gemeinsamer Stapel könnte Änderungen anderer überschreiben.
- **Sammelaktionen aus den Ansichten** wiederverwendet, damit Rechte, Fehler und Rückgängig an einer Stelle bleiben.
- **Bündel ab 25 Endgeräten** ohne Gäste und mit genau einem Nachbarn. Sie sind eine Zeile an der Karte, kein eigenes Element, das man verschieben müsste.
- **Umschalt für die Auswahl,** weil Ziehen auf der freien Fläche den Ausschnitt bewegt. Für den Finger gibt es einen Knopf.

## Folgen
- Die Schnittstelle und das Datenbankschema bleiben unverändert.
- Bündel sind auch im Druck zusammengefasst. Die Geräte stehen dort einzeln in der Liste.
