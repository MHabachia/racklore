# 0003: Rechte als vorberechnete Scopes

**Kontext.** Suche, Graph, Listen und Anhänge müssen dieselben vererbten Rechte schnell prüfen.

**Alternativen.** Baum bei jeder Abfrage durchlaufen; Rechte je Benutzer und Knoten speichern.

**Entscheidung.** Jeder Knoten verweist auf den Scope des nächsten Vorfahren mit eigenen Regeln. Pro Rolle gilt die nächstgelegene Regel,
über mehrere Rollen die höchste Stufe. Fachmethoden verlangen einen `access.Viewer`, dessen Nullwert nichts darf.

**Folgen.** Listen filtern über wenige Scope-IDs. Verschieben und Regeländerungen schreiben den Teilbaum um, auch Knoten im Papierkorb.
Verborgenes antwortet mit 404.
