# Architektur

Racklore ist ein modularer Monolith: ein Go-Programm mit eingebauter Oberfläche, SQLite oder PostgreSQL und lokalem Dateispeicher oder S3.
Warum etwas so gelöst ist und was es kostet, steht in den [Entscheidungen](adr).

## Grundgedanken
- Ordner und Einträge liegen in einem gemeinsamen Baum. Ein Server und eine Anleitung sind dieselbe Art Objekt mit unterschiedlichem Typ.
- Markdown ist die einzige gespeicherte Quelle für Seiteninhalte. Der visuelle Editor ist eine Sicht darauf.
- Rechte sind als Bereiche vorberechnet. Suche, Karte, Listen und Dateien benutzen denselben Filter.
- Was sich berechnen lässt, wird nicht gespeichert, zum Beispiel Konflikte.

## Aufbau
```
cmd/racklore/          Start, Migration, Backup, Wiederherstellung
internal/
  config/              Umgebungsvariablen und ihre Prüfung
  httpapi/             Schnittstelle und Middleware, keine Fachlogik
  auth/  access/       Anmeldung, Sitzungen, zweiter Faktor; Rollen und Rechte
  node/  entrytype/    Baum und Einträge; Typen und Felder
  content/             Markdown, Bereinigung, Verweise
  relation/  cable/    Beziehungen und Ausfall; Kabel und Netzplan
  inventory/  network/ Tabellen, Netze, Racks, Konflikte
  discovery/           Erkennung über Proxmox, UniFi, Docker, OPNsense, FRITZ!Box
  monitor/  notify/    Status-Checks; Meldungen und Webhooks
  file/  blob/         Uploads, Vorschau; Ablage lokal oder in S3
  transfer/  backup/   Import und Export; Backups
  outbound/            geprüfte ausgehende Verbindungen
  store/               Datenbankzugriff und Migrationen je Datenbank
web/                   SvelteKit-Oberfläche, im Programm eingebettet
deploy/                Vorlagen für Proxys und Erkennung
```

Abhängigkeiten zeigen nur nach innen: `httpapi` benutzt die Fachmodule, diese beschreiben als Schnittstelle, was sie von `store` brauchen.

## Technik
| Bereich | Wahl |
|---|---|
| Server | Go, chi und huma; die OpenAPI-Beschreibung entsteht aus den Go-Typen |
| Datenbank | SQLite ohne CGo oder PostgreSQL über pgx, Migrationen mit goose |
| Seiten | goldmark, bereinigt mit bluemonday |
| Oberfläche | SvelteKit und Svelte als statischer Build, TypeScript, Tiptap und CodeMirror |
| Diagramme | Mermaid, erst bei Bedarf geladen |

Redis, Nachrichtenwarteschlange und eigene Suchmaschine fehlen bewusst: Hintergrundarbeit läuft im selben Prozess, gesucht wird in der Datenbank.

## Schnittstelle
Die Oberfläche benutzt dieselbe API wie eigene Skripte, unter `/api/v1`. Fehler folgen RFC 9457. Wer einen Eintrag speichert, nennt die bekannte
Fassung und bekommt 409, wenn inzwischen jemand anderes gespeichert hat. Die Beschreibung steht im Betrieb unter `/api-docs`.

Ab 1.1.0 gilt [SemVer](https://semver.org/lang/de/): Innerhalb von 1.x fällt in der API nichts weg und ändert nichts seine Bedeutung. Neues kann dazukommen.
