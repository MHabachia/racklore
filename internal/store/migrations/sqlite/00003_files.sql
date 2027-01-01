-- +goose Up
-- Inhalte liegen außerhalb der Datenbank unter ihrer Prüfsumme. Gleiche Inhalte belegen den Platz nur einmal.
CREATE TABLE blobs (
    sha256     TEXT PRIMARY KEY,
    size       INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE file_folders (
    id         TEXT PRIMARY KEY,
    parent_id  TEXT REFERENCES file_folders (id),
    title      TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE INDEX file_folders_parent ON file_folders (parent_id);

-- Eine Datei liegt entweder in der Ablage oder gehört zu einem Eintrag und folgt dann dessen Rechten.
CREATE TABLE files (
    id         TEXT PRIMARY KEY,
    folder_id  TEXT REFERENCES file_folders (id),
    entry_id   TEXT REFERENCES entries (node_id),
    name       TEXT NOT NULL,
    version    INTEGER NOT NULL,
    updated_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER,
    CHECK (folder_id IS NULL OR entry_id IS NULL)
);
CREATE INDEX files_folder ON files (folder_id);
CREATE INDEX files_entry ON files (entry_id);

CREATE TABLE file_versions (
    file_id    TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    sha256     TEXT NOT NULL REFERENCES blobs (sha256),
    mime       TEXT NOT NULL,
    category   TEXT NOT NULL,
    text       TEXT NOT NULL DEFAULT '', -- für die Suche ausgelesen
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (file_id, version)
);
CREATE INDEX file_versions_blob ON file_versions (sha256);

CREATE TABLE file_tags (
    file_id TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (file_id, tag)
);
CREATE INDEX file_tags_tag ON file_tags (tag);

CREATE TABLE file_usages (
    file_id TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    PRIMARY KEY (file_id, node_id)
);
CREATE INDEX file_usages_node ON file_usages (node_id);

-- +goose Down
DELETE FROM search_fts WHERE rowid IN (SELECT rowid FROM search_docs WHERE kind = 'file');
DELETE FROM search_tri WHERE rowid IN (SELECT rowid FROM search_docs WHERE kind = 'file');
DELETE FROM search_docs WHERE kind = 'file';
DROP TABLE file_usages;
DROP TABLE file_tags;
DROP TABLE file_versions;
DROP TABLE files;
DROP TABLE file_folders;
DROP TABLE blobs;
