# 0002: SQLite zuerst, PostgreSQL in Phase 6

**Kontext.** SQLite soll Standard sein, PostgreSQL optional.

**Alternativen.** Beide ab Phase 1; ein ORM als Zwischenschicht.

**Entscheidung.** Fachmodule definieren ihre Datenschnittstelle selbst, `internal/store` erfüllt sie für SQLite. Eine Schreibverbindung reiht
Schreibzugriffe ein, ein getrennter Lesepool ist auf Lesen beschränkt. Treiber ist `modernc.org/sqlite` ohne CGo.

**Folgen.** Einfacher Bau für amd64 und arm64. Für PostgreSQL ist später eine zweite Umsetzung samt Migrationen nötig, unter anderem für `json_each` und `IS ?`.
