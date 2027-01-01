# 0025: Gestalt des Netzplans

Stand: 2027-01-01. Status: angenommen. Ergänzt 0023 und 0024.

## Kontext
Alle Geräte sahen gleich aus, und Medium und VLAN einer Verbindung standen nur in den Einzelheiten. Ziehen auf der freien Fläche verschob die Ansicht,
obwohl die meisten damit Geräte markieren wollten.

## Entscheidungen
- **Form nach Geräteart, Farbe nach VLAN.** Zwei Bedeutungen für dieselbe Farbe wären nicht zu unterscheiden. Nur die Firewall ist farbig, weil sie die
  Grenze im Netz ist. Form, Linienart und Nummer tragen die Bedeutung auch ohne Farbe.
- **Ableiten statt speichern:** Gefundene Verbindungen haben kein Feld für Medium und VLAN. Der Plan liest das Medium aus der Notiz der Quelle und das VLAN
  aus dem Netz des Endgeräts, sofern es eindeutig ist, und nennt beides „vermutlich“. Verworfen: eigene Felder an der Beziehung. Sie änderten Schema und
  Schnittstelle und könnten der Adresse widersprechen. Kosten: Ändert sich das Notizformat der Quellen, muss der Plan mitziehen.
- **Zu eigenen Kabeln wird nichts geraten.** Ein fehlendes VLAN bleibt dort sichtbar offen.
- **Jede Karte hat ihre Maße.** Anordnung, Ausrichten und Auswahl rechnen damit. Ein Switch wird breiter, wenn seine Ports es brauchen, bis zu einer Grenze.
- **Buchsen stehen in der Reihenfolge ihrer Ziele,** nicht ihrer Nummern. Sonst kreuzen sich die Leitungen.
- **Ziehen markiert, das Mausrad verschiebt.** So arbeiten Zeichenprogramme. Kosten: Wer 1.3.0 kennt, muss umlernen, deshalb ein einmaliger Hinweis.
  Mit dem Finger verschiebt Ziehen weiter die Ansicht, sonst käme man auf dem Handy nicht vom Fleck.

## Folgen
- Schnittstelle und Datenbankschema bleiben unverändert.
- Gespeicherte Anordnungen bleiben. Größere Karten können sich darin berühren.
