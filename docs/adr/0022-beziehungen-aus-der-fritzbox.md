# 0022: Beziehungen aus der FRITZ!Box

Stand: 2027-01-01. Status: angenommen.

## Kontext
Proxmox, UniFi und Docker lieferten Beziehungen, die FRITZ!Box nur eine Liste der Geräte. Karte und Netzplan blieben damit leer.

## Entscheidungen
- **Quelle ist die Mesh-Liste** (`X_AVM-DE_GetMeshListPath`). Sie braucht dasselbe Recht wie die Geräteliste. Der Aufbau folgt den
  Schemas des Herstellers von FRITZ!OS 7.00 bis 8.25. Die älteste nennt keinen Master, dann beginnt Racklore bei der abgefragten Box.
- **Richtung selbst bestimmt:** Die Liste nennt Verbindungen ohne Richtung und mit Schleifen. Racklore geht vom Mesh-Master aus nach außen, Kabel vor
  Funk. Jedes Gerät hängt so an genau einer Stelle.
- **„Verbunden mit“ statt Kabel:** Der Anschluss steht nur als Notiz. Hinter „LAN 1“ kann ein Switch stecken, den die Box nicht sieht, ein Kabel zu
  behaupten wäre falsch.
- **UniFi geht vor,** wenn es für dasselbe Gerät den Switch oder Access Point kennt.
- **Ohne Liste gilt der letzte Stand.** Die Geräte kommen trotzdem, und die Quelle trägt einen Hinweis.
- **Notizen:** Ein Scan ersetzt nur „LAN“, „LAN 2“, „WLAN“ und „Powerline“. Alles andere gilt als selbst geschrieben.

## Folgen und Offenes
- Wechselt ein WLAN-Gerät den Repeater, wechselt beim nächsten Scan auch die Beziehung. Das steht jedes Mal im Audit-Log.
- An einer echten FRITZ!Box ist die Auswertung noch nicht geprüft.
