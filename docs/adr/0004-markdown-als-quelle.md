# 0004: Markdown ist die einzige gespeicherte Quelle

**Kontext.** WYSIWYG und Markdown sollen ohne Inhaltsverlust umschaltbar sein.

**Alternativen.** HTML oder das JSON des Editors speichern; beides parallel speichern.

**Entscheidung.** Gespeichert wird nur Markdown. Der Server wandelt es in HTML um und bereinigt es; rohes HTML wird nicht übernommen.

**Folgen.** Inhalte bleiben exportierbar und vergleichbar. Der Editor in Phase 2 darf nur anbieten, was sich in Markdown ausdrücken lässt.
