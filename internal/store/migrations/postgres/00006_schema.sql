-- +goose Up
-- Das vollständige Schema in dem Stand, den SQLite mit derselben Nummer hat. Ab hier laufen beide gemeinsam weiter.

-- Vergleicht und sortiert ohne Unterschied zwischen Groß- und Kleinschreibung, wie NOCASE in SQLite.
CREATE COLLATION nocase (provider = icu, locale = 'und-u-ks-level2', deterministic = false);
CREATE FUNCTION instr(text, text) RETURNS integer LANGUAGE sql IMMUTABLE PARALLEL SAFE RETURN strpos($1, $2);

-- Zeitstempel sind Unix-Millisekunden in UTC.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL,
    username_key  TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    disabled      BIGINT NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    created_at    BIGINT NOT NULL
);

CREATE TABLE roles (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL UNIQUE,
    is_admin BIGINT NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    builtin  BIGINT NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1))
);

CREATE TABLE user_roles (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role ON user_roles (role_id);

CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

-- Ein Scope ist ein Bereich des Baums mit eigenen Regeln. Der Wurzel-Scope hat keinen Knoten.
CREATE TABLE acl_scopes (
    id        TEXT PRIMARY KEY,
    node_id   TEXT UNIQUE,
    parent_id TEXT REFERENCES acl_scopes (id) DEFERRABLE,
    CHECK ((node_id IS NULL) = (parent_id IS NULL))
);
CREATE INDEX acl_scopes_parent ON acl_scopes (parent_id);

CREATE TABLE acl_rules (
    scope_id TEXT NOT NULL REFERENCES acl_scopes (id) ON DELETE CASCADE,
    role_id  TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    level    BIGINT NOT NULL CHECK (level BETWEEN 0 AND 3),
    PRIMARY KEY (scope_id, role_id)
);

CREATE TABLE nodes (
    id              TEXT PRIMARY KEY,
    kind            TEXT NOT NULL CHECK (kind IN ('folder', 'entry')),
    parent_id       TEXT REFERENCES nodes (id) DEFERRABLE,
    position        BIGINT NOT NULL,
    title           TEXT NOT NULL,
    slug            TEXT NOT NULL,
    acl_scope_id    TEXT NOT NULL REFERENCES acl_scopes (id) DEFERRABLE,
    created_by      TEXT REFERENCES users (id) ON DELETE SET NULL,
    updated_by      TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at      BIGINT NOT NULL,
    updated_at      BIGINT NOT NULL,
    deleted_at      BIGINT,
    -- Wurzel der Löschaktion, damit ein Teilbaum gemeinsam wiederherstellbar ist.
    deleted_root_id TEXT,
    CHECK (parent_id IS NULL OR parent_id <> id),
    CHECK ((deleted_at IS NULL) = (deleted_root_id IS NULL))
);
CREATE INDEX nodes_parent ON nodes (parent_id, position);
CREATE INDEX nodes_scope ON nodes (acl_scope_id);
ALTER TABLE acl_scopes ADD CONSTRAINT acl_scopes_node FOREIGN KEY (node_id) REFERENCES nodes (id) ON DELETE CASCADE DEFERRABLE;

CREATE TABLE entry_types (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    category TEXT NOT NULL CHECK (category IN ('doc', 'infra', 'custom')),
    icon     TEXT NOT NULL,
    builtin  BIGINT NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
    position BIGINT NOT NULL
);

CREATE TABLE type_fields (
    id       TEXT PRIMARY KEY,
    type_id  TEXT NOT NULL REFERENCES entry_types (id) ON DELETE CASCADE,
    key      TEXT NOT NULL,
    label    TEXT NOT NULL,
    kind     TEXT NOT NULL,
    options  TEXT NOT NULL DEFAULT '[]',
    required BIGINT NOT NULL DEFAULT 0 CHECK (required IN (0, 1)),
    position BIGINT NOT NULL,
    UNIQUE (type_id, key)
);

CREATE TABLE entries (
    node_id  TEXT PRIMARY KEY REFERENCES nodes (id) ON DELETE CASCADE,
    type_id  TEXT NOT NULL REFERENCES entry_types (id),
    status   TEXT NOT NULL DEFAULT '',
    body_md  TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    reviewed_at BIGINT,
    reviewed_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    review_days BIGINT CHECK (review_days BETWEEN 0 AND 3650) -- NULL: Vorgabe, 0: nie
);
CREATE INDEX entries_type ON entries (type_id);

CREATE TABLE field_values (
    node_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    field_id TEXT NOT NULL REFERENCES type_fields (id) ON DELETE CASCADE,
    v_text   TEXT NOT NULL,
    v_num    DOUBLE PRECISION,
    PRIMARY KEY (node_id, field_id)
);
CREATE INDEX field_values_text ON field_values (field_id, v_text);
CREATE INDEX field_values_num ON field_values (field_id, v_num);

CREATE TABLE interfaces (
    id       TEXT PRIMARY KEY,
    node_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    mac      TEXT NOT NULL DEFAULT '',
    position BIGINT NOT NULL
);
CREATE INDEX interfaces_node ON interfaces (node_id, position);

CREATE TABLE addresses (
    interface_id TEXT NOT NULL REFERENCES interfaces (id) ON DELETE CASCADE,
    -- 16 Byte, IPv4 als IPv4-mapped IPv6. Damit sind Bereichsabfragen möglich.
    ip           BYTEA NOT NULL CHECK (length(ip) = 16),
    position     BIGINT NOT NULL,
    PRIMARY KEY (interface_id, ip)
);
CREATE INDEX addresses_ip ON addresses (ip);

CREATE TABLE ports (
    node_id     TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    position    BIGINT NOT NULL,
    bind_ip     TEXT NOT NULL DEFAULT '',
    host_port   BIGINT NOT NULL CHECK (host_port BETWEEN 0 AND 65535),
    target_port BIGINT NOT NULL CHECK (target_port BETWEEN 1 AND 65535),
    proto       TEXT NOT NULL CHECK (proto IN ('tcp', 'udp')),
    PRIMARY KEY (node_id, position)
);

CREATE TABLE audit_log (
    id      TEXT PRIMARY KEY,
    at      BIGINT NOT NULL,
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

-- Jede gespeicherte Fassung eines Eintrags als vollständiger Schnappschuss.
CREATE TABLE revisions (
    node_id    TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    revision   BIGINT NOT NULL,
    content    TEXT NOT NULL, -- JSON von node.Content
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (node_id, revision)
);

CREATE TABLE drafts (
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id       TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    base_revision BIGINT NOT NULL,
    content       TEXT NOT NULL,
    updated_at    BIGINT NOT NULL,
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
    updated_at BIGINT NOT NULL,
    CHECK ((kind = 'template') = (type_id IS NOT NULL))
);

-- Der Text ist beim Schreiben schon in Wörter zerlegt, klein geschrieben und ohne Akzente, wie bei SQLite.
CREATE TABLE search_docs (
    rowid  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind   TEXT NOT NULL,
    ref_id TEXT NOT NULL,
    title  TEXT NOT NULL,
    tags   TEXT NOT NULL,
    fields TEXT NOT NULL,
    body   TEXT NOT NULL,
    parts  TEXT NOT NULL, -- Titel und Felder für Teiltreffer
    head   TSVECTOR NOT NULL, -- Titel, Schlagworte und Felder: klein und deshalb schnell zu bewerten
    words  TSVECTOR NOT NULL, -- alles
    UNIQUE (kind, ref_id)
);
CREATE INDEX search_docs_words ON search_docs USING gin (words);

CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);

-- Inhalte liegen außerhalb der Datenbank unter ihrer Prüfsumme. Gleiche Inhalte belegen den Platz nur einmal.
CREATE TABLE blobs (
    sha256     TEXT PRIMARY KEY,
    size       BIGINT NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE TABLE file_folders (
    id         TEXT PRIMARY KEY,
    parent_id  TEXT REFERENCES file_folders (id) DEFERRABLE,
    title      TEXT NOT NULL,
    created_at BIGINT NOT NULL,
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE INDEX file_folders_parent ON file_folders (parent_id);

-- Eine Datei liegt entweder in der Ablage oder gehört zu einem Eintrag und folgt dann dessen Rechten.
CREATE TABLE files (
    id         TEXT PRIMARY KEY,
    folder_id  TEXT REFERENCES file_folders (id),
    entry_id   TEXT REFERENCES entries (node_id),
    name       TEXT NOT NULL,
    version    BIGINT NOT NULL,
    updated_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    deleted_at BIGINT,
    CHECK (folder_id IS NULL OR entry_id IS NULL)
);
CREATE INDEX files_folder ON files (folder_id);
CREATE INDEX files_entry ON files (entry_id);

CREATE TABLE file_versions (
    file_id    TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    version    BIGINT NOT NULL,
    sha256     TEXT NOT NULL REFERENCES blobs (sha256),
    mime       TEXT NOT NULL,
    category   TEXT NOT NULL,
    text       TEXT NOT NULL DEFAULT '', -- für die Suche ausgelesen
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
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

-- Die erlaubten Arten stehen im Paket relation.
CREATE TABLE relations (
    id         TEXT PRIMARY KEY,
    source_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    target_id  TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    created_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    UNIQUE (source_id, target_id, type),
    CHECK (source_id <> target_id)
);
CREATE INDEX relations_target ON relations (target_id);

-- Anordnung der Karte je Benutzer. scope ist leer für die globale Karte, sonst der Eintrag in der Mitte.
CREATE TABLE graph_positions (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scope   TEXT NOT NULL,
    node_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    x       DOUBLE PRECISION NOT NULL,
    y       DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (user_id, scope, node_id)
);

CREATE TABLE rack_placements (
    node_id TEXT PRIMARY KEY REFERENCES entries (node_id) ON DELETE CASCADE,
    rack_id TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    unit    BIGINT NOT NULL CHECK (unit >= 1), -- unterste Höheneinheit
    height  BIGINT NOT NULL CHECK (height >= 1),
    face    TEXT NOT NULL CHECK (face IN ('front', 'rear', 'both')),
    CHECK (node_id <> rack_id)
);
CREATE INDEX rack_placements_rack ON rack_placements (rack_id);

CREATE TABLE saved_views (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    shared     BIGINT NOT NULL DEFAULT 0 CHECK (shared IN (0, 1)),
    config     TEXT NOT NULL, -- JSON von view.Config
    updated_at BIGINT NOT NULL
);
CREATE INDEX saved_views_owner ON saved_views (owner_id);

CREATE TABLE dashboard_items (
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    view_id  TEXT NOT NULL REFERENCES saved_views (id) ON DELETE CASCADE,
    position BIGINT NOT NULL,
    PRIMARY KEY (user_id, view_id)
);

-- Zeitleiste über alle Einträge.
CREATE INDEX revisions_created ON revisions (created_at);

-- Konten bei externen Anmeldediensten. Benutzer ohne lokales Passwort haben einen leeren password_hash.
CREATE TABLE identities (
    provider   TEXT NOT NULL CHECK (provider IN ('oidc', 'ldap', 'saml')),
    subject    TEXT NOT NULL,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (provider, subject)
);
CREATE INDEX identities_user ON identities (user_id);

CREATE TABLE api_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   BYTEA NOT NULL UNIQUE,
    read_only    BIGINT NOT NULL CHECK (read_only IN (0, 1)),
    created_at   BIGINT NOT NULL,
    expires_at   BIGINT, -- NULL: unbegrenzt
    last_used_at BIGINT
);
CREATE INDEX api_tokens_user ON api_tokens (user_id);

CREATE TABLE totp (
    user_id    TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret     BYTEA NOT NULL, -- verschlüsselt, siehe Paket secret
    confirmed  BIGINT NOT NULL DEFAULT 0 CHECK (confirmed IN (0, 1)),
    last_step  BIGINT NOT NULL DEFAULT 0, -- zuletzt benutztes Zeitfenster, jeder Code gilt nur einmal
    created_at BIGINT NOT NULL
);

CREATE TABLE recovery_codes (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL,
    PRIMARY KEY (user_id, code_hash)
);

CREATE TABLE share_links (
    id         TEXT PRIMARY KEY,
    node_id    TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    created_by TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL
);
CREATE INDEX share_links_node ON share_links (node_id);

CREATE TABLE comments (
    id         TEXT PRIMARY KEY,
    node_id    TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
    body       TEXT NOT NULL,
    created_at BIGINT NOT NULL,
    edited_at  BIGINT
);
CREATE INDEX comments_node ON comments (node_id, created_at);

CREATE TABLE favorites (
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id    TEXT NOT NULL REFERENCES nodes (id) ON DELETE CASCADE,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (user_id, node_id)
);

CREATE TABLE recent_views (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id   TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    viewed_at BIGINT NOT NULL,
    PRIMARY KEY (user_id, node_id)
);
CREATE INDEX recent_views_user ON recent_views (user_id, viewed_at);

-- Wer einen Ordner beobachtet, beobachtet alles darin.
CREATE TABLE watches (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES nodes (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, node_id)
);
CREATE INDEX watches_node ON watches (node_id);

CREATE TABLE notifications (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    node_id    TEXT NOT NULL REFERENCES nodes (id) ON DELETE CASCADE,
    actor_id   TEXT REFERENCES users (id) ON DELETE SET NULL,
    event      TEXT NOT NULL,
    created_at BIGINT NOT NULL,
    read_at    BIGINT
);
CREATE INDEX notifications_user ON notifications (user_id, created_at);

CREATE TABLE webhooks (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    url        TEXT NOT NULL,
    events     TEXT NOT NULL, -- JSON-Liste
    secret     BYTEA NOT NULL, -- verschlüsselt
    active     BIGINT NOT NULL CHECK (active IN (0, 1)),
    created_at BIGINT NOT NULL
);

CREATE TABLE webhook_deliveries (
    id         TEXT PRIMARY KEY,
    webhook_id TEXT NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event      TEXT NOT NULL,
    payload    TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('pending', 'delivered', 'failed')),
    attempts   BIGINT NOT NULL DEFAULT 0,
    next_at    BIGINT NOT NULL,
    status     BIGINT NOT NULL DEFAULT 0, -- HTTP-Status der letzten Antwort
    error      TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL
);
CREATE INDEX webhook_deliveries_due ON webhook_deliveries (state, next_at);
CREATE INDEX webhook_deliveries_hook ON webhook_deliveries (webhook_id, created_at);

CREATE INDEX nodes_deleted ON nodes (deleted_root_id) WHERE deleted_root_id IS NOT NULL;


-- Vermutete Zugangsdaten in Seiten. Gespeichert wird nur eine Prüfsumme, nie der Wert.
CREATE TABLE secret_hints (
    node_id     TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    rule        TEXT NOT NULL,
    line        BIGINT NOT NULL,
    dismissed   BIGINT NOT NULL DEFAULT 0 CHECK (dismissed IN (0, 1)),
    PRIMARY KEY (node_id, fingerprint)
);

CREATE TABLE checks (
    node_id    TEXT PRIMARY KEY REFERENCES entries (node_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('http', 'tcp', 'ping')),
    target     TEXT NOT NULL,
    interval_s BIGINT NOT NULL CHECK (interval_s >= 30),
    insecure   BIGINT NOT NULL CHECK (insecure IN (0, 1)), -- Zertifikat nicht prüfen
    enabled    BIGINT NOT NULL CHECK (enabled IN (0, 1)),
    state      TEXT NOT NULL CHECK (state IN ('unknown', 'up', 'down')),
    since      BIGINT NOT NULL,
    checked_at BIGINT,
    latency_ms BIGINT NOT NULL DEFAULT 0,
    error      TEXT NOT NULL DEFAULT '',
    fails      BIGINT NOT NULL DEFAULT 0, -- Fehlschläge in Folge
    next_at    BIGINT NOT NULL
);
CREATE INDEX checks_due ON checks (enabled, next_at);

-- +goose Down
DROP TABLE checks, secret_hints, webhook_deliveries, webhooks, notifications, watches, recent_views, favorites, comments, share_links, recovery_codes, totp, api_tokens, identities, dashboard_items, saved_views, rack_placements, graph_positions, relations, file_usages, file_tags, file_versions, files, file_folders, blobs, settings, search_docs, library, node_tags, wiki_links, drafts, revisions, audit_log, ports, addresses, interfaces, field_values, entries, type_fields, entry_types, nodes, acl_rules, acl_scopes, sessions, user_roles, roles, users CASCADE;
DROP FUNCTION instr(text, text);
DROP COLLATION nocase;
