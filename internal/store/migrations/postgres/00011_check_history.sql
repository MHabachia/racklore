-- +goose Up
-- Ablauf des Zertifikats: wann es endet, ab wann zu warnen ist und für welches Ende schon gewarnt wurde.
ALTER TABLE checks ADD COLUMN cert_expires BIGINT;
ALTER TABLE checks ADD COLUMN cert_warn_at BIGINT;
ALTER TABLE checks ADD COLUMN cert_warned BIGINT;

-- Verlauf je Stunde. Einzelne Messungen werden nicht aufbewahrt.
CREATE TABLE check_hours (
    node_id     TEXT NOT NULL REFERENCES checks (node_id) ON DELETE CASCADE,
    hour        BIGINT NOT NULL, -- Beginn der Stunde
    checks      BIGINT NOT NULL,
    failed      BIGINT NOT NULL,
    latency_sum BIGINT NOT NULL, -- nur gelungene Prüfungen
    latency_max BIGINT NOT NULL,
    up_ms       BIGINT NOT NULL, -- gemessene Zeit; was fehlt, wurde nicht gemessen
    down_ms     BIGINT NOT NULL,
    PRIMARY KEY (node_id, hour)
);

CREATE TABLE check_outages (
    node_id TEXT NOT NULL REFERENCES checks (node_id) ON DELETE CASCADE,
    began   BIGINT NOT NULL,
    ended   BIGINT, -- NULL: dauert an
    reason  TEXT NOT NULL,
    PRIMARY KEY (node_id, began)
);

-- +goose Down
DROP TABLE check_outages;
DROP TABLE check_hours;
ALTER TABLE checks DROP COLUMN cert_warned;
ALTER TABLE checks DROP COLUMN cert_warn_at;
ALTER TABLE checks DROP COLUMN cert_expires;
