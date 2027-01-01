-- +goose Up
-- Zeitstempel sind Unix-Millisekunden in UTC.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL,
    username_key  TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    disabled      INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    created_at    INTEGER NOT NULL
);

CREATE TABLE roles (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL UNIQUE,
    is_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    builtin  INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1))
);

CREATE TABLE user_roles (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role ON user_roles (role_id);

CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

-- Ein Scope ist ein Bereich des Baums mit eigenen Regeln. Der Wurzel-Scope hat keinen Knoten.
CREATE TABLE acl_scopes (
    id        TEXT PRIMARY KEY,
    node_id   TEXT UNIQUE REFERENCES nodes (id) ON DELETE CASCADE,
    parent_id TEXT REFERENCES acl_scopes (id),
    CHECK ((node_id IS NULL) = (parent_id IS NULL))
);
CREATE INDEX acl_scopes_parent ON acl_scopes (parent_id);

CREATE TABLE acl_rules (
    scope_id TEXT NOT NULL REFERENCES acl_scopes (id) ON DELETE CASCADE,
    role_id  TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    level    INTEGER NOT NULL CHECK (level BETWEEN 0 AND 3),
    PRIMARY KEY (scope_id, role_id)
);

CREATE TABLE nodes (
    id              TEXT PRIMARY KEY,
    kind            TEXT NOT NULL CHECK (kind IN ('folder', 'entry')),
    parent_id       TEXT REFERENCES nodes (id),
    position        INTEGER NOT NULL,
    title           TEXT NOT NULL,
    slug            TEXT NOT NULL,
    acl_scope_id    TEXT NOT NULL REFERENCES acl_scopes (id),
    created_by      TEXT REFERENCES users (id) ON DELETE SET NULL,
    updated_by      TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    deleted_at      INTEGER,
    -- Wurzel der Löschaktion, damit ein Teilbaum gemeinsam wiederherstellbar ist.
    deleted_root_id TEXT,
    CHECK (parent_id IS NULL OR parent_id <> id),
    CHECK ((deleted_at IS NULL) = (deleted_root_id IS NULL))
);
CREATE INDEX nodes_parent ON nodes (parent_id, position);
CREATE INDEX nodes_scope ON nodes (acl_scope_id);

CREATE TABLE entry_types (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    category TEXT NOT NULL CHECK (category IN ('doc', 'infra', 'custom')),
    icon     TEXT NOT NULL,
    builtin  INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
    position INTEGER NOT NULL
);

CREATE TABLE type_fields (
    id       TEXT PRIMARY KEY,
    type_id  TEXT NOT NULL REFERENCES entry_types (id) ON DELETE CASCADE,
    key      TEXT NOT NULL,
    label    TEXT NOT NULL,
    kind     TEXT NOT NULL,
    options  TEXT NOT NULL DEFAULT '[]',
    required INTEGER NOT NULL DEFAULT 0 CHECK (required IN (0, 1)),
    position INTEGER NOT NULL,
    UNIQUE (type_id, key)
);

CREATE TABLE entries (
    node_id  TEXT PRIMARY KEY REFERENCES nodes (id) ON DELETE CASCADE,
    type_id  TEXT NOT NULL REFERENCES entry_types (id),
    status   TEXT NOT NULL DEFAULT '',
    body_md  TEXT NOT NULL DEFAULT '',
    revision INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX entries_type ON entries (type_id);

CREATE TABLE field_values (
    node_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    field_id TEXT NOT NULL REFERENCES type_fields (id) ON DELETE CASCADE,
    v_text   TEXT NOT NULL,
    v_num    REAL,
    PRIMARY KEY (node_id, field_id)
);
CREATE INDEX field_values_text ON field_values (field_id, v_text);
CREATE INDEX field_values_num ON field_values (field_id, v_num);

CREATE TABLE interfaces (
    id       TEXT PRIMARY KEY,
    node_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    mac      TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL
);
CREATE INDEX interfaces_node ON interfaces (node_id, position);

CREATE TABLE addresses (
    interface_id TEXT NOT NULL REFERENCES interfaces (id) ON DELETE CASCADE,
    -- 16 Byte, IPv4 als IPv4-mapped IPv6. Damit sind Bereichsabfragen möglich.
    ip           BLOB NOT NULL CHECK (length(ip) = 16),
    position     INTEGER NOT NULL,
    PRIMARY KEY (interface_id, ip)
);
CREATE INDEX addresses_ip ON addresses (ip);

CREATE TABLE ports (
    node_id     TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    bind_ip     TEXT NOT NULL DEFAULT '',
    host_port   INTEGER NOT NULL CHECK (host_port BETWEEN 0 AND 65535),
    target_port INTEGER NOT NULL CHECK (target_port BETWEEN 1 AND 65535),
    proto       TEXT NOT NULL CHECK (proto IN ('tcp', 'udp')),
    PRIMARY KEY (node_id, position)
);

CREATE TABLE audit_log (
    id      TEXT PRIMARY KEY,
    at      INTEGER NOT NULL,
    user_id TEXT,
    action  TEXT NOT NULL,
    subject TEXT NOT NULL DEFAULT '',
    detail  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_log_at ON audit_log (at);

INSERT INTO roles (id, name, is_admin, builtin) VALUES
    ('admin', 'Admin', 1, 1),
    ('editor', 'Editor', 0, 1),
    ('viewer', 'Viewer', 0, 1);
INSERT INTO acl_scopes (id, node_id, parent_id) VALUES ('root', NULL, NULL);
INSERT INTO acl_rules (scope_id, role_id, level) VALUES ('root', 'editor', 2), ('root', 'viewer', 1);

-- +goose Down
DROP TABLE audit_log;
DROP TABLE ports;
DROP TABLE addresses;
DROP TABLE interfaces;
DROP TABLE field_values;
DROP TABLE entries;
DROP TABLE type_fields;
DROP TABLE entry_types;
DROP TABLE acl_rules;
PRAGMA defer_foreign_keys = ON;
DROP TABLE nodes;
DROP TABLE acl_scopes;
DROP TABLE sessions;
DROP TABLE user_roles;
DROP TABLE roles;
DROP TABLE users;
