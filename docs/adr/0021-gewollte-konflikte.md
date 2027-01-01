# 0021: Gewollte Konflikte ausblenden

Stand: 2027-01-01. Status: angenommen.

## Kontext
Manche Konflikte sind Absicht, zum Beispiel eine gemeinsame IP für Ausfallsicherheit. Sie blieben für immer stehen und verdeckten die echten.

## Entscheidungen
- **Konflikte werden weiter berechnet, nicht gespeichert.** Gespeichert ist nur, für welche Einträge jemand einen Konflikt hingenommen hat.
- **Die Kennung beschreibt den Ort,** etwa Netz und Adresse oder Maschine und Port. Die Beteiligten stehen einzeln in `conflict_dismissals`.
  Verborgen ist ein Konflikt nur, wenn alle dabei sind. Ein neues Gerät mit derselben Adresse fällt deshalb wieder auf.
- **Nötig ist das Recht, alle Beteiligten zu bearbeiten.** Sonst könnte jemand eine Warnung zu fremden Einträgen abschalten.
- **Verborgenes bleibt auffindbar:** Die Oberfläche nennt die Anzahl und zeigt die Liste auf Knopfdruck. Beides steht im Audit-Log.

Alternative: ein Feld am Eintrag, das alle Konflikte abschaltet. Es würde auch künftige, ungewollte verbergen.

## Folgen
- Schema 13. Zurück zu einer älteren Version geht es nur über ein Backup.
- Verschwindet ein gewollter Konflikt und kommt mit denselben Einträgen wieder, bleibt er ausgeblendet.
- Wer nur einen Teil der Beteiligten sieht, blendet den Konflikt nur für diese aus. Alle anderen sehen ihn weiter.
