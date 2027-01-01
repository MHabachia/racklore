# Sicherheitsrichtlinie

*English below.*

## Unterstützte Versionen

Korrekturen gibt es nur für die jeweils neueste Version.

| Version | Unterstützt |
|---|---|
| neueste `1.x` | ja |
| ältere und alle Betas | nein, bitte aktualisieren |

## Eine Lücke melden

**Bitte kein öffentliches Issue anlegen.** Melde die Lücke vertraulich über GitHub:
[Sicherheitslücke melden](https://github.com/MHabachia/racklore/security/advisories/new).

Hilfreich sind:
- Version oder Image-Tag und Art der Installation (Proxy, Datenbank, Anmeldung)
- Schritte zum Nachstellen und was ein Angreifer damit erreicht
- Logs nur ohne Passwörter, Tokens und private Adressen

Racklore ist ein Freizeitprojekt, feste Antwortzeiten gibt es deshalb nicht. Bitte veröffentliche Einzelheiten erst, wenn eine korrigierte Version
bereitsteht oder wir einen Termin vereinbart haben. Auf Wunsch wirst du in den Versionshinweisen genannt.

## Was dazugehört

Zum Beispiel: Zugriff ohne ausreichende Rechte, Umgehen der Anmeldung, eingeschleuste Skripte, Zugriff auf interne Netze über Checks oder Webhooks,
Ausbruch aus dem Upload-Verzeichnis, Geheimnisse in Logs.

**Nicht dazu gehören** Angriffe, die bereits Administratorrechte oder Zugriff auf den Docker-Host brauchen, Betrieb ohne HTTPS sowie Funde aus
automatischen Scannern ohne nachvollziehbare Auswirkung.

Teste nur an deiner eigenen Installation. Schutzmaßnahmen und bekannte Grenzen stehen in [docs/sicherheit.md](docs/sicherheit.md).

---

## Security policy (English)

Only the latest release receives fixes. **Please do not open a public issue.** Report vulnerabilities privately through
[GitHub security advisories](https://github.com/MHabachia/racklore/security/advisories/new), including the version, steps to reproduce and impact.
This is a spare-time project without guaranteed response times. Please keep details private until a fixed release is available.
