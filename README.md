<img src="web/static/icon-192.png" alt="" width="72">

# Racklore

[![CI](https://github.com/MHabachia/racklore/actions/workflows/ci.yml/badge.svg)](https://github.com/MHabachia/racklore/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/MHabachia/racklore)](https://github.com/MHabachia/racklore/releases)
[![Lizenz: AGPL-3.0](https://img.shields.io/badge/Lizenz-AGPL--3.0-blue)](LICENSE)

Selbst gehostetes Wiki mit Inventar für Homelabs. Hosts, VMs, Container, Netzwerke und Anleitungen liegen
in einem gemeinsamen Baum. Jeder Eintrag hat strukturierte Felder und eine frei schreibbare Seite.

*Self-hosted wiki and inventory for homelabs. One container, SQLite or PostgreSQL, no telemetry. The interface is available in English and German,
the documentation is in German.*

> [!WARNING]
> Racklore ist jung und noch nicht unabhängig geprüft. Mach es nur im Heimnetz oder per VPN erreichbar und lass die
> [Backups](#backup) auf einen anderen Datenträger schreiben.

![Übersicht: Hosts mit ihren VMs und Containern, Ausfälle und Konflikte](docs/bilder/uebersicht.jpg)

## Funktionen

- **Inventar:** Hosts, VMs, LXC, Container, Netze, Geräte, Racks und eigene Typen mit eigenen Feldern
- **Automatische Erkennung:** liest Proxmox, UniFi, Docker, OPNsense und FRITZ!Box, schlägt Gefundenes vor und hält übernommene Einträge aktuell
- **Symbole:** je Geräteart (Router, Firewall, Switch, NAS und mehr) oder eigenes Symbol für jeden Eintrag
- **Wiki:** visueller Editor oder Markdown, `[[Verweise]]` mit Backlinks, Verlauf, Vorlagen, Mermaid
- **Beziehungen:** Karte des ganzen Homelabs und „Was fällt aus, wenn …?“
- **Netzplan:** Kabel mit Ports und VLANs, Weg vom Internet zu jedem Dienst, Startreihenfolge nach einem Stromausfall
- **Notfall-Handbuch:** alles Nötige auf Papier, als PDF oder Markdown, für den Fall, dass auch Racklore steht
- **Ansichten:** Baum, Tabelle, Kanban, Zeitleiste, Racks und Netze mit IP-Belegung und Reservierungen
- **Prüfungen:** doppelte IPs und Ports, Gewolltes lässt sich ausblenden, Erreichbarkeit mit Verlauf, ablaufende Zertifikate, Passwörter in Seiten, lange nicht geprüfte Einträge
- **Dateien:** Vorschau, Versionen und Suche in Anhängen, lokal oder in S3
- **Zugang:** Rechte je Ordner und Eintrag, OIDC, LDAP, SAML, zweiter Faktor, API-Tokens
- **Sicherheitsnetz:** tägliche geprüfte Backups, Meldungen aufs Handy über ntfy oder Gotify, Webhooks, „Rückgängig“ nach Löschen, Verschieben und Statuswechsel
- **Schnell erfasst:** Einträge duplizieren, Status, IP und Schlagworte per Klick ändern, mehrere Einträge auf einmal bearbeiten
- **Import:** Docker Compose, Markdown-Ordner, BookStack
- **Keine Telemetrie:** Nach Updates sucht Racklore nur auf Knopfdruck oder, wenn du es einschaltest, täglich bei GitHub

| | |
|---|---|
| ![Netzplan vom Internet bis zu den Hosts](docs/bilder/netzplan.jpg) Netzplan | ![Startreihenfolge nach einem Stromausfall](docs/bilder/startreihenfolge.jpg) Startreihenfolge |
| ![Notfall-Handbuch mit Kapitelauswahl und Netzplan](docs/bilder/handbuch.jpg) Notfall-Handbuch zum Ausdrucken | ![Verlauf eines Status-Checks mit Verfügbarkeit, Antwortzeit und Ausfällen](docs/bilder/verlauf.jpg) Verlauf eines Checks |
| ![Karte der Beziehungen](docs/bilder/karte.jpg) Karte der Beziehungen | ![Belegung der Netze](docs/bilder/netze.jpg) Belegung der Netze |
| ![Rack-Ansicht](docs/bilder/rack.jpg) Rack mit Höheneinheiten | ![Prüfungen](docs/bilder/pruefungen.jpg) Konflikte und Erreichbarkeit |
| ![Tabelle im hellen Design](docs/bilder/tabelle-hell.jpg) Tabelle, helles Design | ![Eintrag mit Reitern und Eigenschaften](docs/bilder/eintrag.jpg) Eintrag mit Eigenschaften |
| ![Verwaltung der automatischen Backups](docs/bilder/backups.jpg) Automatische Backups | ![Meldung an Gotify einrichten](docs/bilder/meldungen.jpg) Meldungen aufs Handy |
| ![Symbol eines Eintrags auswählen](docs/bilder/symbole.jpg) Symbol auswählen | ![Von Proxmox, UniFi und Docker gefundene Geräte](docs/bilder/gefunden.jpg) Automatisch gefunden |

Wie du damit arbeitest, steht im [Handbuch](docs/handbuch.md).

## Installation

Voraussetzung: Docker mit Compose, auf amd64 oder arm64.

```bash
curl -O https://raw.githubusercontent.com/MHabachia/racklore/main/docker-compose.yml
```

```bash
docker compose up -d
```

Beim ersten Start steht ein einmaliges Setup-Token im Log:

```bash
docker compose logs racklore
```

Öffne <http://localhost:8080>, gib das Token ein und lege das Administratorkonto an. Ein Standardpasswort gibt es nicht.
Danach führt die Karte „Erste Schritte“ auf der Übersicht durch Netzfreigabe, erste Quelle, Netz, Backup und Meldungen.

Für den Betrieb hinter Caddy, Traefik oder Nginx Proxy Manager siehe [deploy/README.md](deploy/README.md).
Ohne HTTPS gehen Passwörter unverschlüsselt durchs Netz.

**Mehr dazu:** [Handbuch](docs/handbuch.md), [Schutzmaßnahmen und Messwerte](docs/sicherheit.md), [Architektur](docs/architektur.md),
[Entscheidungen](docs/adr), [Änderungen](CHANGELOG.md)

## Konfiguration

Umgebungsvariablen, zum Beispiel in einer `.env` neben der `docker-compose.yml`:

| Variable | Standard | Bedeutung |
|---|---|---|
| `RACKLORE_PORT` | `8080` | Port auf dem Host (nur Compose) |
| `RACKLORE_BASE_URL` | leer | öffentliche Adresse wie `https://wiki.example.org` |
| `RACKLORE_TRUSTED_PROXIES` | leer | Adressen oder Netze der Proxys, durch Komma getrennt |

Weitere Variablen gehören in eine Datei `racklore.env` neben der `docker-compose.yml`. Sie enthält oft Geheimnisse, also nicht einchecken.
Was schon in der `docker-compose.yml` steht, hat Vorrang.

| Variable | Standard | Bedeutung |
|---|---|---|
| `RACKLORE_MAX_UPLOAD` | `250MB` | größte erlaubte Datei, z. B. `2GB` |
| `RACKLORE_S3_ENDPOINT` | leer | Dateien in S3 statt unter `/data/blobs`, z. B. `https://s3.example.org` |
| `RACKLORE_S3_BUCKET` | leer | vorhandener Bucket |
| `RACKLORE_S3_REGION` | `us-east-1` | Region |
| `RACKLORE_S3_ACCESS_KEY`, `RACKLORE_S3_SECRET_KEY` | leer | Zugangsdaten mit Lese- und Schreibrecht auf den Bucket |
| `RACKLORE_SECRET_KEY` | `/data/secret.key` | verschlüsselt Geheimnisse in der Datenbank, erzeugt mit `openssl rand -base64 32` |
| `RACKLORE_BACKUP_EVERY` | `24h` | Abstand der automatischen Backups, mindestens `1h`; `0` schaltet ab |
| `RACKLORE_BACKUP_KEEP` | `7` | so viele automatische Backups bleiben |
| `RACKLORE_BACKUP_DIR` | `/data/backups` | Zielordner im Container, siehe [Backup](#backup) |
| `RACKLORE_OUTBOUND_ALLOW` | leer | interne Netze, die Status-Checks, Quellen, Meldungen und BookStack-Import erreichen dürfen, z. B. `192.168.10.0/24` |
| `RACKLORE_GOTENBERG_URL` | leer | eigener [Gotenberg](https://gotenberg.dev)-Container für den PDF-Export, z. B. `http://gotenberg:3000` |
| `RACKLORE_DATABASE_URL` | leer | PostgreSQL statt SQLite, siehe unten |
| `RACKLORE_PASSWORD_MANAGER_URL` | leer | Verweis, den Racklore statt gefundener Passwörter einsetzt, z. B. `https://vault.example.org` |
| `RACKLORE_REVIEW_DAYS` | `180` | erinnert an Einträge, die so lange niemand geprüft hat, `0` = nie |
| `RACKLORE_TRASH_DAYS` | `0` | leert den Papierkorb nach so vielen Tagen, `0` = nie |
| `RACKLORE_AUDIT_DAYS` | `365` | löscht alte Einträge im Audit-Log, `0` = nie |
| `RACKLORE_SESSION_TTL` | `720h` | Dauer einer Sitzung |
| `RACKLORE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` oder `error` |
| `RACKLORE_ADDR` | `:8080` | Adresse im Container |
| `RACKLORE_DATA_DIR` | `/data` | Datenordner im Container |

### Wohin mit den Daten?

Alles liegt unter `/data`. **Lege diesen Ordner nicht auf eine NFS- oder SMB-Freigabe**, SQLite kann dort Daten
beschädigen. Lass ihn lokal und kopiere die Backups aufs NAS.

Bei einem Bind-Mount statt des Volumes muss der Ordner dem Benutzer 65532 gehören:

```bash
sudo chown -R 65532:65532 ./data
```

### PostgreSQL statt SQLite

SQLite reicht für ein Homelab und braucht keinen weiteren Dienst. PostgreSQL ab Version 15 lohnt sich, wenn du es ohnehin betreibst und sicherst:

```dotenv
RACKLORE_DATABASE_URL=postgres://racklore:PASSWORT@db:5432/racklore?sslmode=disable
```

`sslmode=disable` gehört nur in ein eigenes Docker-Netz, sonst nimm `verify-full`. `/data` bleibt nötig für Dateien, Schlüssel und Kopien vor
Migrationen. Eine Datenbank gehört genau einer Racklore-Instanz, eine zweite startet nicht.

**Wechseln** geht in beide Richtungen über Backup und Restore: Backup anlegen, `RACKLORE_DATABASE_URL` setzen oder entfernen, dann wie
unten wiederherstellen. Die alte Datenbank bleibt dabei unberührt.

## Benutzer und Rechte

Unter „Verwaltung“ legst du Benutzer und Rollen an. Welche Rolle was darf, steht am Ordner oder Eintrag unter „Mehr → Rechte“ und
vererbt sich nach unten. Es zählt die nächstgelegene Angabe, bei mehreren Rollen die höchste Stufe. Administratoren dürfen alles.

### Externe Anmeldung

OIDC und SAML brauchen `RACKLORE_BASE_URL`. Ein Konto entsteht bei der ersten Anmeldung. Gibt es den
Benutzernamen schon, wird es **nicht** übernommen: Melde dich mit Passwort an und verknüpfe den Dienst unter „Konto“.
Den zweiten Faktor verlangt Racklore bei lokalem Passwort. Bei externer Anmeldung ist dafür der Dienst zuständig.

| Variable | Standard | Bedeutung |
|---|---|---|
| `RACKLORE_AUTH_SIGNUP` | `true` | neue Konten bei der ersten Anmeldung |
| `RACKLORE_AUTH_DEFAULT_ROLE` | leer | Rolle neuer Konten, z. B. `Viewer`; leer = sieht nichts |
| `RACKLORE_AUTH_GROUP_ROLES` | leer | Gruppen zu Rollen, z. B. `homelab=Editor;admins=Admin`; wird bei jeder Anmeldung abgeglichen |
| `RACKLORE_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET` | leer | Rückkehradresse beim Dienst: `<BASE_URL>/api/v1/auth/oidc/callback` |
| `RACKLORE_OIDC_NAME`, `_SCOPES`, `_GROUPS_CLAIM` | `OpenID Connect`, `openid profile`, `groups` | Beschriftung, Umfang und Feld mit den Gruppen |
| `RACKLORE_LDAP_URL` | leer | `ldaps://…`; `ldap://` nur mit `RACKLORE_LDAP_STARTTLS=true` oder bewusst mit `RACKLORE_LDAP_INSECURE=true` |
| `RACKLORE_LDAP_BASE_DN`, `_BIND_DN`, `_BIND_PASSWORD` | leer | Suchbasis und Konto zum Suchen |
| `RACKLORE_LDAP_USER_FILTER` | `(uid={username})` | |
| `RACKLORE_LDAP_ID_ATTRIBUTE`, `_USERNAME_ATTRIBUTE`, `_NAME_ATTRIBUTE` | `entryUUID`, `uid`, `cn` | |
| `RACKLORE_LDAP_GROUP_BASE_DN`, `_GROUP_FILTER` | leer, `(member={dn})` | |
| `RACKLORE_SAML_IDP_METADATA` | leer | Adresse oder Datei; braucht HTTPS. Eigene Metadaten: `<BASE_URL>/api/v1/auth/saml/metadata` |
| `RACKLORE_SAML_NAME`, `_USERNAME_ATTRIBUTE`, `_NAME_ATTRIBUTE`, `_GROUPS_ATTRIBUTE` | `SAML`, leer (= NameID), `displayName`, `groups` | |

## Import und Export

- **Tabelle:** „CSV“ über der Tabelle speichert alle Treffer des Filters mit den gewählten Spalten. Für Skripte: `GET /api/v1/entries.csv`.
- **Markdown:** ZIP oder Ordner, auch aus Obsidian. **BookStack:** über dessen API, nur für Administratoren.
- Der neue Ordner erbt die Rechte seines Ortes. Exportierte Rechte, Verlauf und Beziehungen kommen nicht mit. Importiere Vertrauliches
  deshalb in einen Ordner mit passenden Rechten.
- **Docker Compose:** legt Container, Volumes und Netzwerke mit Ports und Beziehungen an. Von Umgebungsvariablen übernimmt der Import nur die
  Namen. `include`, `extends` und `env_file` liest er nicht, sondern nennt sie als Hinweis.
- PDF entsteht über die Druckansicht im Browser, mit Gotenberg auch direkt auf dem Server.

## Automatische Erkennung

Unter „Verwaltung → Quellen“ verbindest du Proxmox VE, UniFi, Docker, OPNsense oder deine FRITZ!Box. Racklore liest dort nur. Schritt für Schritt:
**[Quellen einrichten](docs/erkennung.md)**.

## Meldungen aufs Handy

Unter „Verwaltung → Meldungen“ richtest du ntfy oder Gotify ein. Vorausgewählt sind Ausfall, Entwarnung, ablaufendes Zertifikat und gescheitertes Backup.

- **ntfy:** Adresse mit Thema am Ende, z. B. `https://ntfy.example.org/homelab`, dazu bei geschützten Themen ein Zugangstoken.
- **Gotify:** Adresse des Servers und das Token einer dort angelegten Anwendung.
- Steht der Dienst im Heimnetz, muss es in `RACKLORE_OUTBOUND_ALLOW` stehen. Scheitert die Testmeldung daran, zeigt Racklore die passende Zeile.
- Einträge in Wartung, geplante und ausgemusterte lösen keine Ausfallmeldung aus. Mehrere gleichzeitige Meldungen kommen als eine.
- Nach 30 Minuten gibt Racklore eine Handy-Meldung auf, denn dann ist sie überholt.
- `ntfy.sh` ist öffentlich: Wer das Thema kennt, liest die Namen deiner Geräte mit.

## API und Webhooks

API-Tokens legst du unter „Konto“ an, die Beschreibung steht im Betrieb unter `/api-docs`.

Webhooks senden `POST` mit JSON (`id`, `event`, `at`, `actor`, `node`, bei `backup.failed` stattdessen `reason`). Prüfe die Signatur mit dem Geheimnis, das beim Anlegen erscheint:
`X-Racklore-Signature` ist `sha256=` und der HMAC-SHA256 über `<X-Racklore-Timestamp>.<Rohdaten>`. Alte Zeitstempel solltest du ablehnen.
Fehlgeschlagene Zustellungen werden nach 1 und 5 Minuten, 30 Minuten, 2 und 12 Stunden wiederholt.

## Dateien

- Den Typ bestimmt der Inhalt, nicht die Endung. Archive werden nur aufgelistet, nie entpackt.
- Eine in einem Eintrag hochgeladene Datei folgt dessen Rechten. Wer sie in eine andere Seite einbindet, gibt sie deren Lesern frei.
- HTML, SVG und PDF liefert der Server nie als eigenständige Seite aus, damit darin enthaltene Skripte nicht laufen.
- Text aus PDFs liest der Browser beim Hochladen aus. Über die API hochgeladene PDFs werden durchsuchbar, sobald sie jemand mit Schreibrecht öffnet.
- Gleiche Inhalte belegen den Speicher nur einmal. Frei wird er erst, wenn eine Datei endgültig aus dem Papierkorb gelöscht ist.
- Ein Wechsel zwischen lokalem Speicher und S3 geht über Backup und Restore.
- Hinter Nginx muss `client_max_body_size` mindestens so groß sein wie `RACKLORE_MAX_UPLOAD`.

## Backup

Racklore sichert sich **alle 24 Stunden selbst** nach `/data/backups` und behält die letzten sieben Stände. Jede Datei wird nach dem Schreiben
zurückgelesen und geprüft. Den Stand siehst du unter „Verwaltung → Backups“, dort startest du auch eines von Hand.

**Lege die Backups auf einen anderen Datenträger**, sonst sind sie bei einem Plattenausfall mit weg. Hänge zum Beispiel einen NAS-Ordner ein:

```yaml
services:
  racklore:
    environment:
      RACKLORE_BACKUP_DIR: /backups
    volumes:
      - /mnt/nas/racklore:/backups
```

Der Ordner muss für die Benutzer-ID `65532` beschreibbar sein. Jeder Stand enthält alle Dateien: Bei 5 GB Anhängen belegen sieben Stände bis zu 35 GB.

Einen Stand holst du so aus dem Container, den Namen zeigt die Verwaltung:

```bash
docker compose cp racklore:/data/backups/racklore-auto-20270101T030000Z.tar.gz racklore-backup.tar.gz
```

Von Hand geht es auch im laufenden Betrieb:

```bash
docker compose exec -T racklore /usr/local/bin/racklore backup --out - > racklore-backup.tar.gz
```

Das Archiv enthält alle Inhalte samt Dateien, auch aus S3, sowie Passwort-Hashes und Sitzungen. Bewahre es geschützt auf.

**Nicht enthalten ist der Schlüssel** `/data/secret.key`. So verrät ein gestohlenes Backup die damit verschlüsselten Geheimnisse nicht. Sichere ihn einmal, getrennt vom Backup:

```bash
docker compose cp racklore:/data/secret.key ./racklore-secret.key
```

Ohne ihn gelten nach einem Umzug nur noch die Wiederherstellungscodes des zweiten Faktors, Webhooks brauchen ein neues Geheimnis und ntfy oder Gotify
ihr Token noch einmal.

## Wiederherstellen

Der Server muss gestoppt sein:

```bash
docker compose stop racklore
```

```bash
docker compose run --rm -T racklore restore --in - --force < racklore-backup.tar.gz
```

```bash
docker compose start racklore
```

Das Archiv wird vor dem Einspielen geprüft. Die bisherigen Daten werden mit `--force` nicht gelöscht, sondern bleiben
in `/data`: bei SQLite als `racklore.db.before-restore-…`, bei PostgreSQL als `racklore-….before-restore.db`.

## Update

Erst ein Backup anlegen, dann das neue Image holen und starten:

```bash
docker compose pull
```

```bash
docker compose up -d
```

Das Image `:1` bekommt alle Versionen bis vor 2.0. Wer selbst entscheiden will, trägt in der `docker-compose.yml` eine feste Version wie `1.1.0` ein.

Das Datenbankschema wird beim Start aktualisiert. Vorher entsteht automatisch eine Kopie unter `/data/backups`.
Eine ältere Version startet danach nicht mehr mit dieser Datenbank. Zurück geht es nur über ein Backup von vor dem Update.

## Sicherheitslücke gefunden?

Bitte nicht als öffentliches Issue melden, sondern wie in der [Sicherheitsrichtlinie](SECURITY.md) beschrieben.

## Entwicklung

Image aus dem Quelltext bauen und starten: `docker compose up -d --build`.

Benötigt Go 1.27 und Node 26.

```bash
cd web && npm ci && npm run build
```

```bash
RACKLORE_DATA_DIR=./data go run ./cmd/racklore
```

Prüfungen: `go vet ./... && go test ./...` sowie in `web/` `npm run check` und `npm test`.
Mit `RACKLORE_TEST_POSTGRES=postgres://…` laufen dieselben Go-Tests gegen PostgreSQL, jeder in einem eigenen Schema.

Browser-Tests laufen gegen eine leere Wegwerf-Instanz, die sie selbst einrichten und mit Beispieldaten füllen, nie gegen deine eigene.
Das Setup-Token steht in deren Log. In `web/` einmalig `npx playwright install chromium`, dann
`RACKLORE_URL=http://localhost:18080 RACKLORE_SETUP_TOKEN=… npm run test:e2e`.

Nach einer Änderung am Logo (`web/static/favicon.svg`, dieselben Pfade stehen in `Brand.svelte`) erzeugt `node scripts/icons.ts` in `web/` ICO und PNG neu.

Vor einer Veröffentlichung erzeugt `npm run pictures` in `web/` alle Bilder der Doku neu. Das braucht nur Docker und rührt eigene Instanzen nicht an.

Nach Änderungen an der API: `go run ./cmd/racklore openapi > web/openapi.json`, dann in `web/` `npm run gen:api`.
Die Beschreibung liegt im Betrieb unter `/api/v1/openapi.json`.

## Lizenz

[AGPL-3.0](LICENSE). Die mitgelieferte Schrift IBM Plex steht unter der SIL Open Font License 1.1, die Liste der
Gerätehersteller aus [silverwind/oui-data](https://github.com/silverwind/oui-data) unter der [BSD-2-Lizenz](internal/discovery/vendors/LICENSE).
