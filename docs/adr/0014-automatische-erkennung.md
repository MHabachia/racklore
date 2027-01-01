# 0014: Automatische Erkennung

Stand: 2026-12-31, Beta 6

## Kontext
Von Hand gepflegte Dokumentation veraltet. Proxmox, UniFi und Docker wissen das meiste schon selbst.

## Entscheidungen
- **Erkennung in Racklore selbst** statt über einen zweiten Dienst. Ein Datenbestand, eine Anmeldung.
- **Eingang statt automatischem Anlegen.** Funde liegen in eigenen Tabellen, bis jemand sie übernimmt. So füllt ein falsch gesetztes Token kein Wiki.
- **Letzter gefundener Wert je Feld.** Stimmt der Eintrag damit überein, folgt er der Quelle. Weicht er ab, hat ihn jemand geändert, und er bleibt.
- **Zuordnung** über MAC, dann VLAN, IP und Name, jeweils nur wenn eindeutig. Mehrdeutiges wird als Widerspruch gemeldet, nicht geraten.
- **Etwas läuft nur an einem Ort.** Steht von Hand ein anderer Träger im Eintrag, legt die Erkennung keinen zweiten an.
- **Nie löschen.** Verschwundenes wird gemeldet. Ein gescheiterter oder unbrauchbarer Scan ändert nichts.
- **Selbst ausgestellte Zertifikate** werden über den bestätigten Fingerabdruck geprüft statt die Prüfung abzuschalten.
- **Docker nur über einen Socket-Proxy.** Direkten Zugriff auf den Socket kann man in Racklore nicht einrichten.
- **IPv6 bleibt weg,** weil sich die Adressen oft täglich ändern und den Verlauf füllen würden.
- **Herstellerliste** aus `silverwind/oui-data` (BSD-2), gekürzt und eingebettet, damit nichts nachgeladen wird.

## Folgen und Offenes
- Schema 9 kommt mit vier Tabellen. Beta 5 lehnt die Datenbank danach ab.
- Funde sieht nur, wer Administrator ist, denn sie haben noch keinen Ordner und damit keine Rechte.
- 2.000 Gäste neben 10.000 Einträgen: Scan 0,6 s gegen eine nachgestellte Proxmox-API, Seite „Gefunden“ 38 ms, 1.000 übernehmen 1,8 s.
- Mit echtem Docker und Socket-Proxy ausgeführt. Proxmox und UniFi liefen nur gegen nachgestellte Server.
