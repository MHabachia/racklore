-- +goose Up
-- Die erlaubten Arten stehen im Paket relation.
CREATE TABLE relations (
    id         TEXT PRIMARY KEY,
    source_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    target_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (source_id, target_id, type),
    CHECK (source_id <> target_id)
);
CREATE INDEX relations_target ON relations (target_id);

-- Anordnung der Karte je Benutzer. scope ist leer für die globale Karte, sonst der Eintrag in der Mitte.
CREATE TABLE graph_positions (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scope   TEXT NOT NULL,
    node_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    x       REAL NOT NULL,
    y       REAL NOT NULL,
    PRIMARY KEY (user_id, scope, node_id)
);

CREATE TABLE rack_placements (
    node_id TEXT PRIMARY KEY REFERENCES entries (node_id) ON DELETE CASCADE,
    rack_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    unit    INTEGER NOT NULL CHECK (unit >= 1), -- unterste Höheneinheit
    height  INTEGER NOT NULL CHECK (height >= 1),
    face    TEXT NOT NULL CHECK (face IN ('front', 'rear', 'both')),
    CHECK (node_id <> rack_id)
);
CREATE INDEX rack_placements_rack ON rack_placements (rack_id);

CREATE TABLE saved_views (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    shared     INTEGER NOT NULL DEFAULT 0 CHECK (shared IN (0, 1)),
    config     TEXT NOT NULL, -- JSON von view.Config
    updated_at INTEGER NOT NULL
);
CREATE INDEX saved_views_owner ON saved_views (owner_id);

CREATE TABLE dashboard_items (
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    view_id  TEXT NOT NULL REFERENCES saved_views (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    PRIMARY KEY (user_id, view_id)
);

-- Zeitleiste über alle Einträge.
CREATE INDEX revisions_created ON revisions (created_at);

-- +goose Down
DROP INDEX revisions_created;
DROP TABLE dashboard_items;
DROP TABLE saved_views;
DROP TABLE rack_placements;
DROP TABLE graph_positions;
DROP TABLE relations;
