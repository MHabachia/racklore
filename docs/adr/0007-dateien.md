# 0007: Dateien

Stand: 2026-12-27, Phase 3

## Kontext
Dateien kommen von Benutzern und können bösartig sein. Sie brauchen dieselben Rechte wie Einträge.

## Entscheidungen
- **Speicher nach Prüfsumme** (SHA-256), lokal oder S3. Namen von Benutzern werden nie zum Pfad. Gleicher Inhalt liegt nur einmal vor.
  Erst wird der Inhalt gespeichert, dann der Datensatz. Bricht es dazwischen ab, bleibt höchstens ein unbenutzter Inhalt liegen.
- **Rechte:** Eine Datei gehört zur Ablage (oberste Ebene) oder zu einem Eintrag. Zusätzlich lesbar ist sie über jeden sichtbaren Eintrag,
  der sie verwendet. Eine Verwendung zählt nur, wenn der Speichernde die Datei selbst sehen darf. Sonst könnte man sich mit einer
  erratenen Kennung Zugriff verschaffen.
- **Auslieferung:** Nur Rasterbilder, Audio und Video öffnet der Browser direkt. HTML kommt als reiner Text, SVG und PDF als Download,
  alles mit eigener CSP samt `sandbox`. SVG erscheint nur über `<img>`, wo keine Skripte laufen.
- **Grenzen der Auswertung:** höchstens 2 gleichzeitig, 5 Sekunden, 256 MB entpackt beim Auflisten von TAR, 8 MB Verzeichnis bei ZIP,
  20 MB je Teil eines Office-Dokuments, 1 MB Text für die Suche.
- **PDF-Text liest der Browser.** Eine gute, reine Go-Bibliothek stand nicht im Plan. Folge: Über die API hochgeladene PDFs sind erst
  durchsuchbar, wenn sie jemand mit Schreibrecht öffnet.
- **pdf.js ohne WebAssembly,** damit die CSP keine Ausnahme braucht. Folge: Gescannte PDFs mit JPEG 2000 oder JBIG2 laden langsamer,
  und Zeichentabellen und Dekoder vergrößern das Image.

## Offen
Unbenutzte Inhalte werden nicht aufgeräumt. 7z, RAR und XZ zeigen nur Metadaten.
