# 0017: Verlauf der Status-Checks, Zertifikate und Spaltenauswahl

Stand: 2026-12-31, Beta 9

## Kontext
Ein Status-Check kannte nur den letzten Zustand. Ob ein Dienst zuverlässig ist oder sein Zertifikat bald abläuft, war nicht zu sehen.

## Entscheidungen
- **Stundenwerte statt Einzelmessungen** (`check_hours`), dazu jeder Ausfall mit Beginn und Ende (`check_outages`). Kosten: Einzelne Messungen lassen
  sich später nicht nachsehen.
- **Verfügbarkeit ist gemessene Zeit.** Jede Prüfung rechnet die Zeit seit der vorigen als erreichbar oder nicht erreichbar an und verteilt sie auf
  die Stunden. Der Anteil gescheiterter Prüfungen wäre falsch, weil nach einem Fehlschlag schneller geprüft wird.
- **Lücken bleiben Lücken:** Liegt mehr als der doppelte Abstand plus eine Minute dazwischen, zählt die Zeit nicht. Ein Ausfall, der vor der Lücke
  bestätigt war, dauert über sie hinweg an.
- **Ein Ausfall beginnt beim ersten Fehlschlag,** auch in der Anzeige „seit wann“. Vorher stand dort der Zeitpunkt der Bestätigung.
- **Der Verlauf gehört zum Ziel.** Ändert sich Art oder Adresse, beginnt er neu. Andere Änderungen beenden nur einen laufenden Ausfall, weil der
  Check wieder bei „unbekannt“ anfängt.
- **Das Zertifikat kommt aus der ohnehin nötigen Verbindung,** auch wenn die Prüfung es ablehnt. Gespeichert wird nur das Datum.
- **Gewarnt wird höchstens 14 Tage vorher, bei kurzlebigen Zertifikaten erst im letzten Sechstel der Laufzeit.** Eine feste Grenze würde bei Zertifikaten, die Stunden oder
  Tage gelten, dauernd warnen.
- **Tage bildet der Browser,** weil nur er die Zeitzone des Benutzers kennt.
- **Unbekannte Spalten werden übergangen statt abgelehnt.** So bleibt eine gespeicherte Ansicht benutzbar, wenn ein Feld gelöscht wurde. Nur die
  Schreibweise der Schlüssel wird geprüft, ausgegeben werden ausschließlich vorhandene Felder.

## Folgen und Offenes
- Schema 11. Beta 8 startet damit nicht, zurück geht es nur über ein Backup.
- Zusätzlicher Platz bei 100 Checks und 90 Tagen: 26 MB in SQLite, 54 MB in PostgreSQL. Geschätzt waren 10 bis 20 MB.
- Ein Ergebnis zählt nur, wenn der Check seit dem Laden unverändert ist. Dafür wird sein bisheriger Termin mit verglichen.
- Racklore überwacht sich nicht selbst. Eine Statusseite ohne Anmeldung gibt es nicht.
