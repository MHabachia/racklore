-- +goose Up
-- Welche Arten von Quellen es gibt, prüft jetzt nur noch der Server. Neue Arten brauchen dann keine Migration mehr.
-- Ersetzt wird allein die Spalte: Die Tabelle neu anzulegen, würde über die Verweise alle Funde mitlöschen.
ALTER TABLE discovery_sources ADD COLUMN new_kind TEXT NOT NULL DEFAULT '';
UPDATE discovery_sources SET new_kind = kind;
ALTER TABLE discovery_sources DROP COLUMN kind;
ALTER TABLE discovery_sources RENAME COLUMN new_kind TO kind;

-- +goose Down
DELETE FROM discovery_sources WHERE kind NOT IN ('proxmox', 'unifi', 'docker');
ALTER TABLE discovery_sources ADD COLUMN old_kind TEXT NOT NULL DEFAULT 'docker' CHECK (old_kind IN ('proxmox', 'unifi', 'docker'));
UPDATE discovery_sources SET old_kind = kind;
ALTER TABLE discovery_sources DROP COLUMN kind;
ALTER TABLE discovery_sources RENAME COLUMN old_kind TO kind;
