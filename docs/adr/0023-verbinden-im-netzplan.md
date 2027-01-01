# 0023: Verbinden im Netzplan

Stand: 2027-01-01. Status: angenommen.

## Kontext
Kabel und Beziehungen entstanden nur über Dialoge mit Auswahllisten. Im Netzplan liegt das Gegenstück aber schon vor Augen.

## Entscheidungen
- **Eigener Anfasser statt Umschalter:** Ziehen an der Karte verschiebt sie schon. Ein Punkt am Rand trennt beide Gesten, ohne dass jemand vorher einen
  Modus wählen muss. Kosten: Er erscheint erst beim Überfahren oder bei der Auswahl.
- **Vorhandene Dialoge:** Nach dem Loslassen öffnet sich der gewohnte Dialog mit beiden Geräten. Prüfung, Rechte und Rückgängig bleiben an einer Stelle.
- **Kabel oder Beziehung wird gefragt,** nicht geraten. So gilt weiter, was ADR 0015 festlegt.
- **Menü selbst gebaut,** ohne Paket: eine Liste mit Pfeiltasten, Esc und Rückgabe des Fokus. Der Rechtsklick des Browsers fehlt dafür im Plan.
- **Langes Drücken** misst Racklore selbst, weil Safari auf dem iPhone dafür kein Ereignis schickt.

## Folgen
- Die Schnittstelle bleibt unverändert, alles geschieht in der Oberfläche.
- Druck und Handbuch zeigen denselben Plan ohne Anfasser und Menü.
