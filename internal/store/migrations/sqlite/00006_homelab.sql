-- +goose Up
ALTER TABLE entries ADD COLUMN reviewed_at INTEGER;
ALTER TABLE entries ADD COLUMN reviewed_by TEXT REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE entries ADD COLUMN review_days INTEGER CHECK (review_days BETWEEN 0 AND 3650); -- NULL: Vorgabe, 0: nie

-- Vermutete Zugangsdaten in Seiten. Gespeichert wird nur eine Prüfsumme, nie der Wert.
CREATE TABLE secret_hints (
    node_id     TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    rule        TEXT NOT NULL,
    line        INTEGER NOT NULL,
    dismissed   INTEGER NOT NULL DEFAULT 0 CHECK (dismissed IN (0, 1)),
    PRIMARY KEY (node_id, fingerprint)
);

CREATE TABLE checks (
    node_id    TEXT PRIMARY KEY REFERENCES entries (node_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('http', 'tcp', 'ping')),
    target     TEXT NOT NULL,
    interval_s INTEGER NOT NULL CHECK (interval_s >= 30),
    insecure   INTEGER NOT NULL CHECK (insecure IN (0, 1)), -- Zertifikat nicht prüfen
    enabled    INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    state      TEXT NOT NULL CHECK (state IN ('unknown', 'up', 'down')),
    since      INTEGER NOT NULL,
    checked_at INTEGER,
    latency_ms INTEGER NOT NULL DEFAULT 0,
    error      TEXT NOT NULL DEFAULT '',
    fails      INTEGER NOT NULL DEFAULT 0, -- Fehlschläge in Folge
    next_at    INTEGER NOT NULL
);
CREATE INDEX checks_due ON checks (enabled, next_at);

-- +goose Down
DROP TABLE checks;
DROP TABLE secret_hints;
ALTER TABLE entries DROP COLUMN review_days;
ALTER TABLE entries DROP COLUMN reviewed_by;
ALTER TABLE entries DROP COLUMN reviewed_at;
