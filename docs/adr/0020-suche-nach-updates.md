# 0020: Info-Seite und Suche nach Updates

Stand: 2026-12-31, Beta 12

## Kontext
Die laufende Version stand nur im Protokoll. Ob es eine neuere gibt, erfuhr man nur auf GitHub. Zugleich verspricht die README, dass Racklore nichts
nach außen meldet.

## Entscheidungen
- **Gesucht wird auf Knopfdruck,** täglich nur nach dem Einschalten. Gesendet werden weder Version noch Kennung der Installation.
- **Der Server fragt, nicht der Browser.** So gelten CSP und die Prüfung ausgehender Verbindungen weiter, und das Ergebnis gilt für alle Administratoren.
- **Racklore vergleicht die Versionen selbst** (`internal/update/version.go`). GitHub sortiert Beta 9 vor Beta 11 und nennt über `latest` keine Vorabversion.
- **Betas nur für Betas.** Wer eine fertige Version benutzt, bekommt keine Vorabversion angeboten.
- **Gespeichert wird in `settings`,** Schlüssel `updates`. Verglichen wird bei jeder Anzeige, deshalb verschwindet der Hinweis nach dem Update von selbst.
- **Kein Update per Knopf:** Dafür bräuchte Racklore den Docker-Socket und damit Root auf dem Host.

## Folgen und Offenes
- Die Adresse des Projekts ist fest eingebaut. Zieht es um, braucht es eine neue Version.
- Server, die nur über einen Proxy ins Internet kommen, können nicht suchen.
