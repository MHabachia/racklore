-- +goose Up
-- Ablauf des Zertifikats: wann es endet, ab wann zu warnen ist und für welches Ende schon gewarnt wurde.
ALTER TABLE checks ADD COLUMN cert_expires INTEGER;
ALTER TABLE checks ADD COLUMN cert_warn_at INTEGER;
ALTER TABLE checks ADD COLUMN cert_warned INTEGER;

-- Verlauf je Stunde. Einzelne Messungen werden nicht aufbewahrt.
CREATE TABLE check_hours (
    node_id     TEXT NOT NULL REFERENCES checks (node_id) ON DELETE CASCADE,
    hour        INTEGER NOT NULL, -- Beginn der Stunde
    checks      INTEGER NOT NULL,
    failed      INTEGER NOT NULL,
    latency_sum INTEGER NOT NULL, -- nur gelungene Prüfungen
    latency_max INTEGER NOT NULL,
    up_ms       INTEGER NOT NULL, -- gemessene Zeit; was fehlt, wurde nicht gemessen
    down_ms     INTEGER NOT NULL,
    PRIMARY KEY (node_id, hour)
) STRICT, WITHOUT ROWID;

CREATE TABLE check_outages (
    node_id TEXT NOT NULL REFERENCES checks (node_id) ON DELETE CASCADE,
    began   INTEGER NOT NULL,
    ended   INTEGER, -- NULL: dauert an
    reason  TEXT NOT NULL,
    PRIMARY KEY (node_id, began)
) STRICT;

-- +goose Down
DROP TABLE check_outages;
DROP TABLE check_hours;
ALTER TABLE checks DROP COLUMN cert_warned;
ALTER TABLE checks DROP COLUMN cert_warn_at;
ALTER TABLE checks DROP COLUMN cert_expires;
