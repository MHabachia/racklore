# Sicherheit

Stand: 2027-01-01. Grundlage sind die OWASP Top 10. Geprüft hat der Entwickler selbst, eine unabhängige Prüfung gab es nicht.

## Schutzmaßnahmen

| Risiko | Maßnahme | Nachweis |
|---|---|---|
| Zugriffskontrolle | Rechte prüft der Server bei jedem Zugriff, auch in Suche, Karte, Dateien, Konflikten und Checks | Tests je Rolle, dazu ein Test, dass jeder nicht öffentliche Endpunkt eine Anmeldung verlangt |
| Kryptografie | Argon2id für Passwörter, TOTP-, Webhook-, ntfy- und Gotify-Geheimnisse sowie Zugangstokens der Quellen verschlüsselt, Schlüssel nicht im Backup | Tests |
| Injection | Parametrisierte Abfragen, HTML wird serverseitig bereinigt, strenge CSP ohne `unsafe-inline` | Tests mit Schadinhalten |
| Unsicheres Design | Kein Standardpasswort, einmaliges Setup-Token | Test |
| Fehlkonfiguration | Container ohne Root, schreibgeschützt, ohne Capabilities | im Container ausgeführt |
| Veraltete Pakete | `govulncheck` und `npm audit`, auch in CI | 2027-01-01: keine Funde, auch nicht im Image (Trivy) |
| Anmeldung | Ratenbegrenzung, zweiter Faktor, Sitzungen widerrufbar, ein zurückgesetztes Passwort beendet auch die API-Tokens | Tests |
| Integrität | Backups mit Prüfsummen, automatische werden nach dem Schreiben zurückgelesen, GitHub-Actions auf feste Stände gepinnt | Tests, Durchsicht |
| Protokollierung | Audit-Log für Änderungen, Anmeldungen und Verwaltung, ohne Geheimnisse | Tests |
| SSRF | Geprüft wird die tatsächlich gewählte IP, keine Weiterleitungen, interne Netze nur per Freigabe, Metadatenadressen nie | Tests für HTTP, TCP und Ping |
| Fremde Daten aus Quellen | Nur lesende Abfragen, höchstens 20 MB je Antwort, Texte bereinigt und begrenzt, Token nur über HTTPS und nur an den Server, für den es eingegeben wurde, selbst ausgestellte Zertifikate nur nach Bestätigung des Fingerabdrucks | Tests mit falschem Zertifikat, kaputten und zu großen Antworten |

Uploads: Größenlimit, Erkennung am Inhalt, Archive werden nie entpackt, beim Markdown-Import höchstens 256 MB Text und nur ein Archiv zugleich, HTML und SVG nie als eigene Seite ausgeliefert.

## Grenzen, die du kennen solltest

- **Kein Ersatz für einen Passwortmanager.** Seiten liegen unverschlüsselt in der Datenbank. Die Warnung vor Zugangsdaten arbeitet mit Mustern
  und übersieht manches.
- **Ohne HTTPS** gehen Passwörter und Sitzungen lesbar durchs Netz. Schalte hinter einem Proxy auch [HSTS](../deploy/README.md#https-erzwingen) ein.
- **Administratoren** können mit Status-Checks prüfen, was in freigegebenen Netzen erreichbar ist. Halte `RACKLORE_OUTBOUND_ALLOW` klein.
  Welche Netze freigegeben sind, sehen nur Administratoren (Test). Ändern lässt es sich nur auf dem Host, nicht in der Oberfläche.
- **Quellen:** Wer Datenbank und `secret.key` hat, kann die Tokens lesen. Gib ihnen nur Leserechte. Den Docker-Socket nie direkt freigeben, auch nicht
  schreibgeschützt: Er bedeutet Root auf dem Host. Der Socket-Proxy der Vorlage weist Schreibzugriffe ab (ausgeführt), zeigt aber alle Container.
- **Netzplan und Ausfall:** Ein Kabel sieht nur, wer beide Enden lesen darf. Endet ein Weg an etwas Verborgenem, steht dort nur, dass er unvollständig ist.
- **Notfall-Handbuch und CSV** enthalten nur, was der Benutzer lesen darf (Tests je Kapitel). Danach schützt sie niemand mehr: Behandle Ausdruck und
  Datei wie einen Netzplan. CSV-Zellen, die als Formel gelesen würden, sind entschärft.
- **Checks** nennen Lesenden die Art des Fehlers, den Verlauf und den Ablauf des Zertifikats, nie das Ziel. Name und Aussteller des Zertifikats speichert
  Racklore nicht, weil sie die Adresse verraten können.
- **Backups** sind nicht verschlüsselt und enthalten alle Inhalte samt Passwort-Hashes. Schütze den Zielordner.
- **Meldungen** nennen den Namen des Eintrags. Ein gespeichertes Token geht nur an den Server, für den es eingegeben wurde.
- **Suche nach Updates:** Racklore fragt GitHub nur auf Knopfdruck oder nach dem Einschalten der täglichen Suche. GitHub sieht dabei die IP-Adresse
  deines Anschlusses und dass dort Racklore läuft, nicht die Version (Test). Ein Update startest du selbst: Dafür bräuchte Racklore den Docker-Socket.
- **SAML** hatte 2026 Lücken in der benutzten Signaturbibliothek. Die eingesetzte Version enthält die Korrektur, SAML ist ohne Konfiguration aus.

## Messwerte

Docker auf einem Mac mit Apple Silicon, 10.000 Einträge, 125 Suchen nacheinander. PostgreSQL 16 lief im Arbeitsspeicher ohne `fsync`,
mit Festplatte wird vor allem das Schreiben langsamer.

| | Ziel | SQLite | PostgreSQL |
|---|---|---|---|
| Suche, höchster Wert | unter 100 ms | 84 ms | 84 ms |
| Suche, Median | – | 9 ms | 17 ms |
| Start | unter 2 s | 0,27 s | 0,09 s |
| RAM im Leerlauf | unter 150 MB | 66 MB | 63 MB, ohne PostgreSQL selbst |
| Import von 9.500 Seiten | – | 45 s | 79 s |

Verlauf der Status-Checks: 100 Checks mit vollen 90 Tagen, höchster von 20 Werten. PostgreSQL lief ebenfalls im Arbeitsspeicher.

| | Ziel | SQLite | PostgreSQL |
|---|---|---|---|
| Alle Checks mit Verfügbarkeit | unter 200 ms | 12 ms | 30 ms |
| Verlauf eines Eintrags | unter 100 ms | 3 ms | 3 ms |
| Zusätzlicher Platz | – | 26 MB | 54 MB |
