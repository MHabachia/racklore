import type { EntryType, ListedEntry, ViewConfig } from './api/client.ts';

type Field = EntryType['fields'][number];
export interface Column {
	key: string;
	field?: Field;
}

/** Alle Spalten, die zur Wahl stehen. Der Titel fehlt, er ist immer zu sehen. */
export function availableColumns(type: EntryType | undefined): Column[] {
	const has = (kind: string) => !type || type.fields.some((f) => f.kind === kind);
	return [
		{ key: 'type' }, { key: 'status' }, { key: 'folder' },
		...(has('interfaces') ? [{ key: 'interfaces' }] : []),
		...(has('ports') ? [{ key: 'ports' }] : []),
		...(type?.fields.filter((f) => f.kind !== 'interfaces' && f.kind !== 'ports').map((field) => ({ key: field.key, field })) ?? []),
		{ key: 'tags' }, { key: 'updated' }
	];
}

/** Gewählte Spalten oder die Vorgabe: ohne Ordner und ohne Felder, die in keiner Zeile stehen. */
export function shownColumns(type: EntryType | undefined, config: Pick<ViewConfig, 'columns' | 'sort'>, items: readonly Pick<ListedEntry, 'fields'>[]): Column[] {
	const all = availableColumns(type);
	if (config.columns?.length) return all.filter((c) => config.columns!.includes(c.key));
	return all.filter((c) => c.field ? config.sort === c.key || items.some((e) => e.fields[c.key]) : c.key !== 'folder' && (c.key !== 'type' || !type));
}

/** Neue Auswahl. Der Titel steht immer darin, damit auch „keine weitere Spalte“ eine Auswahl ist. */
export const toggleColumn = (shown: readonly Column[], key: string): string[] => {
	const keys = shown.map((c) => c.key);
	return ['title', ...(keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key])];
};
