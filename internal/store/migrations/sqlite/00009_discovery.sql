-- +goose Up
-- Quellen der automatischen Erkennung. Zugangsdaten sind verschlüsselt.
CREATE TABLE discovery_sources (
    id           TEXT PRIMARY KEY,
    kind         TEXT NOT NULL CHECK (kind IN ('proxmox', 'unifi', 'docker')),
    name         TEXT NOT NULL,
    config       TEXT NOT NULL,
    secret       BLOB NOT NULL,
    interval_s   INTEGER NOT NULL CHECK (interval_s >= 0), -- 0: nur von Hand
    next_at      INTEGER NOT NULL,
    scanned_at   INTEGER,          -- letzter Versuch
    succeeded_at INTEGER,          -- letzter Erfolg
    error        TEXT NOT NULL DEFAULT '',
    fails        INTEGER NOT NULL DEFAULT 0, -- Fehlschläge in Folge
    hints        TEXT NOT NULL DEFAULT '[]',
    created_at   INTEGER NOT NULL
) STRICT;

-- Zuletzt gelesener Stand und die Zuordnung zu einem Eintrag.
CREATE TABLE discovery_items (
    source_id     TEXT NOT NULL REFERENCES discovery_sources (id) ON DELETE CASCADE,
    ref           TEXT NOT NULL,
    data          TEXT NOT NULL,
    node_id       TEXT REFERENCES entries (node_id) ON DELETE SET NULL,
    ignored       INTEGER NOT NULL DEFAULT 0 CHECK (ignored IN (0, 1)),
    first_seen    INTEGER NOT NULL,
    last_seen     INTEGER NOT NULL,
    missing_since INTEGER,
    PRIMARY KEY (source_id, ref)
) STRICT;
CREATE INDEX discovery_items_node ON discovery_items (node_id);

-- Je Eintrag und Angabe: was die Erkennung zuletzt eingetragen hat und was sie abweichend vorfindet.
CREATE TABLE discovery_values (
    node_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    key     TEXT NOT NULL,
    applied TEXT,                  -- NULL: noch nie eingetragen
    found   TEXT NOT NULL DEFAULT '', -- leer: keine Abweichung
    PRIMARY KEY (node_id, key)
) STRICT;

-- Von der Erkennung angelegte Beziehungen. Ohne relation_id hat sie jemand entfernt, dann bleibt sie weg.
CREATE TABLE discovery_relations (
    source_node TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    target_node TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    type        TEXT NOT NULL,
    origin      TEXT NOT NULL REFERENCES discovery_sources (id) ON DELETE CASCADE,
    relation_id TEXT REFERENCES relations (id) ON DELETE SET NULL,
    PRIMARY KEY (source_node, target_node, type)
) STRICT;
CREATE INDEX discovery_relations_relation ON discovery_relations (relation_id);

-- +goose Down
DROP TABLE discovery_relations;
DROP TABLE discovery_values;
DROP TABLE discovery_items;
DROP TABLE discovery_sources;
