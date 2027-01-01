-- +goose Up
-- Neben Webhooks gehen Meldungen auch an ntfy und Gotify. Dort liegt in secret das Zugangstoken.
ALTER TABLE webhooks ADD COLUMN kind TEXT NOT NULL DEFAULT 'webhook' CHECK (kind IN ('webhook', 'ntfy', 'gotify'));
ALTER TABLE webhooks ADD COLUMN lang TEXT NOT NULL DEFAULT 'de' CHECK (lang IN ('de', 'en'));

-- +goose Down
ALTER TABLE webhooks DROP COLUMN lang;
ALTER TABLE webhooks DROP COLUMN kind;
