-- +goose Up
-- Jede gespeicherte Fassung eines Eintrags als vollständiger Schnappschuss.
CREATE TABLE revisions (
    node_id    TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    revision   INTEGER NOT NULL,
    content    TEXT NOT NULL, -- JSON von node.Content
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (node_id, revision)
);

CREATE TABLE drafts (
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id       TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    base_revision INTEGER NOT NULL,
    content       TEXT NOT NULL,
    updated_at    INTEGER NOT NULL,
    PRIMARY KEY (user_id, node_id)
);
CREATE INDEX drafts_node ON drafts (node_id, updated_at);

CREATE TABLE wiki_links (
    source_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    target_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    PRIMARY KEY (source_id, target_id)
);
CREATE INDEX wiki_links_target ON wiki_links (target_id);

CREATE TABLE node_tags (
    node_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (node_id, tag)
);
CREATE INDEX node_tags_tag ON node_tags (tag);

-- Vorlagen gehören zu einem Eintragstyp, Textbausteine sind überall einbindbar.
CREATE TABLE library (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('template', 'snippet')),
    type_id    TEXT REFERENCES entry_types (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    body       TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK ((kind = 'template') = (type_id IS NOT NULL))
);

-- Die rowid verbindet beide Volltextindizes mit dem Objekt.
CREATE TABLE search_docs (
    rowid  INTEGER PRIMARY KEY,
    kind   TEXT NOT NULL,
    ref_id TEXT NOT NULL,
    UNIQUE (kind, ref_id)
);
CREATE VIRTUAL TABLE search_fts USING fts5 (title, tags, fields, body, tokenize = 'unicode61 remove_diacritics 2', prefix = '2 3');
-- Teiltreffer in Namen und technischen Werten, etwa "168.10" oder "roxm".
CREATE VIRTUAL TABLE search_tri USING fts5 (title, fields, tokenize = 'trigram');

CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);

-- +goose Down
DROP TABLE settings;
DROP TABLE search_tri;
DROP TABLE search_fts;
DROP TABLE search_docs;
DROP TABLE library;
DROP TABLE node_tags;
DROP TABLE wiki_links;
DROP TABLE drafts;
DROP TABLE revisions;
