-- +goose Up
-- Kabel zwischen zwei Einträgen. Anders als Beziehungen darf es zwischen zwei Geräten mehrere geben.
CREATE TABLE cables (
    id         TEXT PRIMARY KEY,
    a_id       TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    a_port     TEXT NOT NULL DEFAULT '',
    b_id       TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    b_port     TEXT NOT NULL DEFAULT '',
    untagged   BIGINT NOT NULL DEFAULT 0 CHECK (untagged BETWEEN 0 AND 4094), -- 0: keins
    tagged     TEXT NOT NULL DEFAULT '[]',
    medium     TEXT NOT NULL DEFAULT '' CHECK (medium IN ('', 'copper', 'fiber', 'dac', 'wifi')),
    speed      BIGINT NOT NULL DEFAULT 0 CHECK (speed >= 0), -- Mbit/s, 0: unbekannt
    label      TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    CHECK (a_id <> b_id)
);
CREATE INDEX cables_a ON cables (a_id);
CREATE INDEX cables_b ON cables (b_id);

-- Freigehaltene Adressen eines Netzes.
CREATE TABLE address_reservations (
    node_id    TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    ip         BYTEA NOT NULL CHECK (length(ip) = 16),
    purpose    TEXT NOT NULL,
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (node_id, ip)
);

-- +goose Down
DROP TABLE address_reservations;
DROP TABLE cables;
