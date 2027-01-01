package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"racklore/internal/entrytype"
	"racklore/internal/problem"
)

func (db *DB) ViewTypes(ctx context.Context, fn func(entrytype.Tx) error) error {
	return run(ctx, db.read, func(t *tx) error { return fn(t) })
}

func (db *DB) UpdateTypes(ctx context.Context, fn func(entrytype.Tx) error) error {
	return run(ctx, db.write, func(t *tx) error { return fn(t) })
}

func (t *tx) Types() ([]entrytype.Type, error) { return t.types("") }

func (t *tx) Type(id string) (entrytype.Type, error) {
	if id == "" {
		return entrytype.Type{}, problem.ErrNotFound
	}
	list, err := t.types(id)
	if err != nil {
		return entrytype.Type{}, err
	}
	if len(list) == 0 {
		return entrytype.Type{}, problem.ErrNotFound
	}
	return list[0], nil
}

// types lädt alle Typen oder, bei gesetzter ID, genau einen.
func (t *tx) types(id string) ([]entrytype.Type, error) {
	types, err := collect(t, func(r *sql.Rows) (x entrytype.Type, err error) {
		x.Fields = []entrytype.Field{}
		err = r.Scan(&x.ID, &x.Name, &x.Category, &x.Icon, &x.Builtin)
		return x, err
	}, `SELECT id, name, category, icon, builtin FROM entry_types WHERE ?1 = '' OR id = ?1
		ORDER BY builtin DESC, position, name`, id)
	if err != nil {
		return nil, err
	}
	index := make(map[string]int, len(types))
	for i, x := range types {
		index[x.ID] = i
	}
	type row struct {
		typeID string
		field  entrytype.Field
	}
	fields, err := collect(t, func(r *sql.Rows) (x row, err error) {
		var options string
		if err = r.Scan(&x.typeID, &x.field.ID, &x.field.Key, &x.field.Label, &x.field.Kind, &options, &x.field.Required); err != nil {
			return x, err
		}
		err = json.Unmarshal([]byte(options), &x.field.Options)
		return x, err
	}, `SELECT type_id, id, key, label, kind, options, required FROM type_fields WHERE ?1 = '' OR type_id = ?1
		ORDER BY type_id, position`, id)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		x := &types[index[f.typeID]]
		x.Fields = append(x.Fields, f.field)
	}
	return types, nil
}

func (t *tx) SaveType(x entrytype.Type) error {
	position := 0
	if x.Builtin {
		for i, b := range entrytype.Builtins() {
			if b.ID == x.ID {
				position = i
			}
		}
	}
	if err := t.exec(`INSERT INTO entry_types (id, name, category, icon, builtin, position) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, category = excluded.category,
			icon = excluded.icon, position = excluded.position`,
		x.ID, x.Name, x.Category, x.Icon, x.Builtin, position); err != nil {
		return err
	}
	keep := make([]string, len(x.Fields))
	for i, f := range x.Fields {
		keep[i] = f.ID
	}
	if err := t.exec("DELETE FROM type_fields WHERE type_id = ? AND id NOT IN (SELECT value FROM json_each(?))",
		x.ID, jsonList(keep)); err != nil {
		return err
	}
	for i, f := range x.Fields {
		if err := t.exec(`INSERT INTO type_fields (id, type_id, key, label, kind, options, required, position)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET label = excluded.label, options = excluded.options,
				required = excluded.required, position = excluded.position`,
			f.ID, x.ID, f.Key, f.Label, f.Kind, jsonList(f.Options), f.Required, i); err != nil {
			return err
		}
	}
	return nil
}

func (t *tx) DeleteType(id string) error { return t.exec("DELETE FROM entry_types WHERE id = ?", id) }

// TypeInUse zählt auch Einträge im Papierkorb, da sie wiederherstellbar bleiben müssen.
func (t *tx) TypeInUse(id string) (used bool, err error) {
	err = t.QueryRowContext(t.ctx, "SELECT EXISTS (SELECT 1 FROM entries WHERE type_id = ?)", id).Scan(&used)
	return used, err
}
