-- +goose Up
-- Gewollte Konflikte. Der Konflikt selbst wird jedes Mal neu berechnet; hier steht nur, für welche Einträge ihn jemand
-- hingenommen hat. Kommt ein weiterer Eintrag dazu, fehlt dessen Zeile, und der Konflikt erscheint wieder.
CREATE TABLE conflict_dismissals (
    conflict     TEXT NOT NULL,
    node_id      TEXT NOT NULL REFERENCES entries (node_id) ON DELETE CASCADE,
    dismissed_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    dismissed_at INTEGER NOT NULL,
    PRIMARY KEY (conflict, node_id)
) STRICT;
CREATE INDEX conflict_dismissals_node ON conflict_dismissals (node_id);

-- +goose Down
DROP TABLE conflict_dismissals;
