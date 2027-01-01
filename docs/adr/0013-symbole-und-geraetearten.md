# 0013: Eigene Symbole und Gerätearten

Stand: 2026-12-31, Beta 5

## Kontext
Das Symbol hing allein am Eintragstyp. Router, Firewall, Modem und Switch sind alle „Gerät“ und sahen deshalb gleich aus.

## Entscheidungen
- **Geräteart als normales Auswahlfeld** an Gerät und Host statt neuer Typen. Vorhandene Einträge behalten Typ, Felder und Beziehungen; Filter,
  Verlauf und Export funktionieren ohne Sonderfall.
- **Reihenfolge:** eigenes Symbol, dann Geräteart, dann Typ. Kennt die Oberfläche einen Namen nicht, gilt er als nicht gesetzt.
- **Der Server prüft nur die Form des Symbolnamens.** Welche Symbole es gibt, steht allein in `web/src/lib/icons.ts`. Ein Test gleicht die
  Gerätearten beider Seiten ab.
- **Fehlt `icon` beim Speichern, bleibt es unverändert.** Sonst löschten ältere Skripte das Symbol. Dasselbe gilt für Fassungen von vor Beta 5.
- **Keine Bilder als Symbol.** SVG kann Skripte enthalten, und eigene Bilder brächten Größe, Rechte und Auslieferung als neue Fragen mit.
- **Karte:** Sigma zeichnet keine Symbole. Sie liegen auf einer zweiten Zeichenfläche darüber, ohne neues Paket, und erscheinen erst ab 7 Pixel Radius.

## Folgen und Offenes
- Schema 8 ergänzt nur die Spalte `entries.icon`. Beta 4 lehnt die Datenbank danach trotzdem ab.
- Der Baum braucht mit 10.000 Einträgen 49 statt 34 ms, weil er die Geräteart mitliest. Das Zeichnen der Karte mit 1.000 Einträgen liegt im Mittel
  bei 4 bis 6 ms, höchstens bei 17 ms je Bild (Mac, Container, ohne Grafikkarte).
- Neue Gerätearten kommen nur mit einer neuen Version dazu.
