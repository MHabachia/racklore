-- +goose Up
-- Welche Arten von Quellen es gibt, prüft jetzt nur noch der Server. Neue Arten brauchen dann keine Migration mehr.
ALTER TABLE discovery_sources DROP CONSTRAINT discovery_sources_kind_check;

-- +goose Down
DELETE FROM discovery_sources WHERE kind NOT IN ('proxmox', 'unifi', 'docker');
ALTER TABLE discovery_sources ADD CONSTRAINT discovery_sources_kind_check CHECK (kind IN ('proxmox', 'unifi', 'docker'));
