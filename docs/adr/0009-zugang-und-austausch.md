# 0009: Zugang, Zusammenarbeit und Austausch

Stand: 2026-12-27, Phase 5

## Kontext
Mehrere Personen und fremde Dienste greifen auf dieselben Daten zu. Verborgenes darf über keinen der neuen Wege sichtbar werden.

## Entscheidungen
- **Gleichnamige Konten werden nie automatisch übernommen.** Sonst könnte sich jeder, der beim Dienst einen Namen frei wählt, als
  Administrator anmelden. Verknüpft wird nur aus einer bestehenden Sitzung heraus.
- **SAML nimmt nur Antworten auf eigene Anfragen an** und ist ohne Konfiguration aus.
- **Der zweite Faktor gilt für lokale Passwörter.** Bei externer Anmeldung verantwortet ihn der Dienst.
- **TOTP- und Webhook-Geheimnisse liegen verschlüsselt** in der Datenbank. Der Schlüssel liegt daneben in einer Datei und fehlt im Backup.
- **API-Tokens** haben höchstens die Rechte ihres Besitzers und erreichen weder Konto noch Verwaltung.
- **Freigabelinks** gelten höchstens 366 Tage und nur, solange ihr Ersteller den Eintrag verwalten darf. Sie zeigen Seite und eingebundene
  Dateien, keine Eigenschaften.
- **Ausgehende Aufrufe** prüfen die tatsächlich gewählte IP, folgen keinen Weiterleitungen und erreichen interne Netze nur per Freigabe.
- **Webhooks** tragen Titel, Typ und Status, nie den Seitentext. Sie entstehen in derselben Transaktion wie die Änderung.
- **Import** läuft einzeln im Hintergrund. Scheitert er, liegt das Angelegte im Papierkorb. Rechte überträgt er nicht.
- **PDF** entsteht im Browser oder in einem eigenen Gotenberg-Container, damit kein Chromium im Image steckt.

## Folgen und Offenes
- Hinweise erscheinen nur in der Anwendung, nicht per E-Mail. Die Oberfläche fragt sie einmal je Minute ab.
- Der BookStack-Import ist nur gegen einen nachgebauten Dienst nach der offiziellen API-Beschreibung geprüft.
