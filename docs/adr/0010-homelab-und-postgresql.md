# 0010: Homelab-Extras und PostgreSQL

Stand: 2026-12-27, Phase 6

## Kontext
Racklore soll auf Fehler im Homelab hinweisen, ohne selbst zur Lücke zu werden. PostgreSQL soll gehen, ohne dass zwei Codebasen entstehen.

## Entscheidungen
- **Ein Satz Abfragen für beide Datenbanken.** Geschrieben sind sie für SQLite, eine kleine Schicht übersetzt Platzhalter und Unterschiede.
  Nur Suche, Schema und Verbindungsaufbau sind getrennt. Dieselben Tests laufen gegen beide.
- **Eine Schreibverbindung auch bei PostgreSQL,** abgesichert durch eine Sperre in der Datenbank. So gilt überall dieselbe Zusage, dass zwischen
  Prüfen und Schreiben nichts dazwischenkommt. Preis: eine zweite Instanz startet nicht, und Massenimporte sind langsamer als bei SQLite.
- **Backups sind immer SQLite-Dateien.** Damit ist Backup und Restore zugleich der Weg zwischen den Datenbanken.
- **Suche in PostgreSQL** nutzt `tsvector` ohne die Erweiterung `pg_trgm`, abweichend vom Plan. Teiltreffer im Titel und in Feldern findet ein
  einfacher Vergleich. Bei mehr als 500 Treffern zählen für die Reihenfolge nur Titel, Schlagworte und Felder. Sehr lange Seiten sind nur mit
  den ersten 512 KB durchsuchbar.
- **Status-Checks** richten nur Administratoren ein, und interne Netze brauchen eine Freigabe. Erst zwei Fehlschläge nacheinander gelten als Ausfall.
  Das Ergebnis steht neben dem eingetragenen Status und überschreibt ihn nie.
- **Ping** nutzt die ICMP-Sockets, die der Kernel ohne Sonderrechte erlaubt. Der Container bleibt ohne Capabilities.
- **Konflikte warnen, sie verhindern nichts.** Ob ein Port doppelt belegt ist, folgt aus „läuft auf“. Ohne diese Beziehung gibt es keine Warnung.
  Konflikte mit verborgenen Einträgen erscheinen nicht, weil der Hinweis sie verriete.
- **Vermutete Zugangsdaten:** Gespeichert werden Ort, Art und ein kurzer Hash, nie der Wert. Warnungen sieht nur, wer die Seite ändern darf.
- **Compose-Import** liest nur den übergebenen Text, nie Dateien oder Umgebung des Servers, und übernimmt keine Werte von Umgebungsvariablen.
- **Kurzbefehle aus einzelnen Tasten** lassen sich abschalten (WCAG 2.1.4).

## Folgen und Offenes
- Die Erkennung von Zugangsdaten arbeitet mit Mustern. Sie übersieht manches und irrt gelegentlich.
- Frühere Fassungen einer Seite behalten einen ersetzten Wert.
- Ein automatischer Test im Browser fehlt, weil dafür kein Paket im Plan steht.
