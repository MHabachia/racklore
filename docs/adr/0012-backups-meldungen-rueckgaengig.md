# 0012: Automatische Backups, Meldungen und Rückgängig

Stand: 2026-12-30, Beta 4

## Kontext
Backups gab es nur per Befehl, Ausfälle nur in der Anwendung und als Webhook, und ein Fehlgriff ließ sich nur umständlich zurücknehmen.

## Entscheidungen
- **Der Server sichert selbst,** statt Cron vorauszusetzen. Maßgeblich ist das Alter der letzten gelungenen Sicherung. Welche es gibt, sagt der
  Ordner; in der Datenbank steht nur das Ergebnis des letzten Versuchs.
- **Erst prüfen, dann umbenennen, dann aufräumen.** Gelöscht werden nur Dateien mit dem eigenen Namensmuster und nur nach einem Erfolg. Dicht
  aufeinander folgende Stände gehen zuerst, damit mehrere von Hand gestartete nicht die älteren Tage verdrängen.
- **Volle Sicherungen statt Zuwachs.** Einfach und einzeln einspielbar, kostet aber Platz. Vorher wird geprüft, ob er reicht.
- **ntfy und Gotify sind Arten von Webhooks.** Versand, Protokoll und SSRF-Schutz sind dieselben, neu sind nur Text und Anmeldung.
  Das Token liegt verschlüsselt in der Spalte `secret` und muss beim Wechsel des Servers neu eingegeben werden.
- **Handy-Meldungen sind für Menschen:** gebündelt, höchstens 30 Minuten alt, still bei Wartung. Webhooks bekommen weiter jedes Ereignis einzeln.
- **Rückgängig rechnet der Browser** und benutzt die vorhandene API. So gelten Rechteprüfung und Audit-Log ohne neue Schnittstelle. Preis: Es gilt nur
  für die letzte Aktion im selben Tab und ist bei mehreren Einträgen nicht unteilbar. Fremde Änderungen überschreibt es nicht.

## Folgen und Offenes
- Schema 7 ergänzt nur zwei Spalten. Beta 3 lehnt die Datenbank danach trotzdem ab.
- Mit 10.000 Einträgen dauert ein Backup 0,7 s, die Suche brauchte währenddessen höchstens 86 ms (Mac, Container, ohne Dateien).
- Zeiten in Meldungen stehen in UTC, weil der Server die Zeitzone des Lesers nicht kennt.
- Backups sind nicht verschlüsselt. E-Mail als Ziel ist auf später verschoben.
