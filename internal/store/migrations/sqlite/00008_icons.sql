-- +goose Up
-- Eigenes Symbol eines Eintrags. Leer: das der Geräteart oder des Typs.
ALTER TABLE entries ADD COLUMN icon TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE entries DROP COLUMN icon;
