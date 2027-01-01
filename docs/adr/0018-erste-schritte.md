# 0018: Erste Schritte und Hinweis zur Netzfreigabe

Stand: 2026-12-31, Beta 10

## Kontext
Nach der Einrichtung war die Übersicht leer. Dass interne Netze gesperrt sind und Racklore Proxmox, UniFi und Docker auslesen kann, erfuhr man erst im
Handbuch oder durch eine Fehlermeldung.

## Entscheidungen
- **Karte statt Assistent.** Die Netzfreigabe braucht einen Neustart. Eine Karte übersteht ihn und zeigt danach den neuen Stand.
- **Haken folgen aus dem Stand,** nicht aus Klicks. Die Regeln stehen in `internal/onboarding`, die Oberfläche rechnet nichts nach.
- **Gespeichert wird nur, ob die Karte sichtbar ist** (`settings`, Schlüssel `onboarding`). Fehlt der Schlüssel, ist die Installation älter und bleibt in Ruhe.
- **Netzfreigabe und Backup-Ziel bleiben Umgebungsvariablen.** Sonst könnte ein übernommenes Administratorkonto die Sperre aufheben oder Backups umleiten.
- **Das Netz wird im Browser geraten,** als /24 um eine private IPv4-Adresse. Bei Namen, IPv6 und öffentlichen Adressen steht dort ein Beispiel.
- **Die Zeile enthält die bisherigen Freigaben,** damit niemand sie beim Übernehmen löscht. Deshalb sehen sie nur Administratoren.
- **Bilder der Doku entstehen per Skript** aus den Beispieldaten der Browser-Tests. Messwerte und Funde liefert das Skript selbst, weil sie Wochen oder
  fremde Geräte bräuchten.

## Folgen und Offenes
- Kein neues Schema, zurück zu Beta 9 geht es ohne Backup.
- Ob die Meldung wirklich auf dem Handy ankommt, weiß Racklore nicht. Der Haken heißt nur: Ein Ziel ist aktiv.
- Beim BookStack-Import nennt die Fehlermeldung weiterhin nur die Variable.
