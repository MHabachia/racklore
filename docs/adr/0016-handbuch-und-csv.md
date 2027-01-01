# 0016: Notfall-Handbuch und CSV-Export

Stand: 2026-12-31, Beta 8

## Kontext
Fällt das Homelab aus, ist auch Racklore nicht erreichbar. Einzelne Einträge ließen sich drucken, ein zusammenhängendes Dokument fehlte.

## Entscheidungen
- **Ein Aufruf liefert alle Kapitel** (`GET /handbook`), aus denselben Bausteinen wie Startreihenfolge, Netze, Kabel und Ausfall. So gelten überall
  dieselben Rechte. Kosten: Kapitel stammen nicht aus derselben Transaktion und können bei gleichzeitigen Änderungen kurz abweichen.
- **Seite und Markdown entstehen im Browser** aus denselben Tabellen (`web/src/lib/handbook.ts`). Der Netzplan wird ohnehin dort gezeichnet.
  Alternative: PDF vom Server über Gotenberg, verworfen, weil der Plan dort fehlen würde. Kosten: Ein Skript bekommt kein fertiges PDF.
- **Unvollständiges steht dabei.** Verbirgt ein Kapitel etwas vor dem Benutzer, weist die Seite darauf hin.
- **Sparsam ab Werk:** MAC-Adressen und Seriennummern liefert der Server nur auf Anforderung.
- **CSV erzeugt der Server,** weil die Oberfläche nur geladene Zeilen kennt. Zellen, die eine Tabellenkalkulation als Formel lesen würde, bekommen ein
  Hochkomma. Die Spaltentitel kommen aus den Texten der Oberfläche, die dafür mit im Programm liegen.

## Folgen und Offenes
- Kein neues Schema, zurück zu Beta 7 geht es ohne Backup.
- VMs und LXCs stehen im Kapitel der Dienste, weil auch bei ihnen zählt, worauf sie laufen.
- Außer Betrieb genommene und geplante Einträge fehlen in den Listen der Geräte und Dienste.
- 10.000 Einträge, 241 mögliche Ausfälle (SQLite): Der Server antwortet in 0,5 s, die Seite steht nach gut 2 s, die CSV-Datei nach 0,07 s. Dafür hält
  der Kabelplan den Zustand ohne Ausfall vor, statt ihn je Gerät neu zu berechnen; vorher waren es 24 s.
- Über 300 Geräte zeichnet der Plan im Handbuch ohne Gäste, sonst wären die Namen auf A4 unlesbar.
- Sprungmarken innerhalb einer Anleitung führen im Handbuch zur ersten gleichnamigen Überschrift.
