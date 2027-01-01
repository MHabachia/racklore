# 0008: Beziehungen, Karte und Ansichten

Stand: 2026-12-27, Phase 4

## Kontext
Einträge sollen sich typisiert verknüpfen lassen, und dieselben Daten sollen in mehreren Darstellungen erscheinen.
Verborgene Einträge dürfen dabei nirgends durchscheinen.

## Entscheidungen
- **Beziehungsarten stehen im Code,** nicht in einer Tabelle. Die Ausfallberechnung braucht feste Bedeutungen; eigene Arten hätten keine.
- **Rechte:** Anlegen und Löschen verlangt Schreibrecht am Ausgangspunkt und Leserecht am Ziel, bei „verbunden mit“ Schreibrecht an einem Ende.
  Karte und Auswertung enden an verborgenen Einträgen und nennen nur deren Anzahl.
- **Was fällt aus?** Der Ausfall wandert über „läuft auf“ und „hängt ab von“ weiter. „Erreichbar über“ und „sichert nach“ ergeben eigene,
  schwächere Stufen. Redundanz kennt das Modell nicht, deshalb heißt das Ergebnis „möglicherweise betroffen“.
- **Beziehungen und Rackplätze gehören nicht zur Fassung** eines Eintrags. Sie betreffen zwei Einträge; das Wiederherstellen des einen
  würde den anderen verändern. Änderungen stehen im Audit-Log. Der Plan sah sie in den Fassungen vor.
- **Netze werden aus den Feldern berechnet** (Subnetz des Netz-Eintrags, IPs der Schnittstellen) statt in eigenen Tabellen gepflegt.
  Es gilt das engste passende Subnetz; bei gleichen Subnetzen entscheidet eine Beziehung zum Netz.
- **Karte mit sigma 4,** nur geladen, wenn sie geöffnet wird. Die Anordnung rechnet ein eigener Algorithmus in einem Web Worker:
  Ein fertiges Paket stand nicht im Plan, und der Bedarf ist klein. Positionen gehören dem Benutzer.
- **SVG entsteht aus den Daten,** nicht aus dem WebGL-Bild. PNG wird aus dem SVG gerechnet.
- **Eine Ansicht steht vollständig in der Adresse.** Gespeicherte Ansichten enthalten nur diese Einstellungen, nie Daten.
  Geteilte Ansichten zeigen jedem nur, was er selbst sehen darf. Teilen darf, wer auf der obersten Ebene schreiben darf.
- **Zeitleiste aus den Fassungen,** daher ohne Verschieben, Löschen und Beziehungen.

## Folgen und Offenes
- Die Karte liest bei jedem Aufruf alle sichtbaren Einträge und Beziehungen.
- sigma fügt ein Stil-Element ein, das die CSP blockiert. Die Regel steht in `app.css`; die Meldung in der Browser-Konsole bleibt.
- Rack- und Netzansicht lassen sich nur nach dem Namen filtern.
