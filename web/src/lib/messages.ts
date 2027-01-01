import { m } from '#lib/paraglide/messages.js';
import { ApiError, type Delivery, type EntryType, type Field } from './api/client.ts';
import type { Column } from './columns.ts';

const all = m as unknown as Record<string, ((args?: object) => string) | undefined>;
const lookup = (key: string, fallback: string) => all[key]?.() ?? fallback;

export const typeName = (t: EntryType) => (t.builtin ? lookup(`type_${t.id}`, t.name) : t.name);
/** Die Symbole der mitgelieferten Typen heißen wie der Typ. */
export const iconLabel = (name: string) => lookup(`icon_${name}`, lookup(`type_${name}`, name));
export const fieldLabel = (t: EntryType, f: Field) => (t.builtin ? lookup(`field_${f.key}`, f.label) : f.label);
const columnNames: Record<string, () => string> = {
	type: m.type, status: m.status, folder: m.folder, interfaces: m.column_addresses, ports: m.column_ports, tags: m.tags, updated: m.column_updated
};
export const columnLabel = (t: EntryType | undefined, c: Column) => (t && c.field ? fieldLabel(t, c.field) : (columnNames[c.key]?.() ?? c.key));
export const optionLabel = (t: EntryType, option: string) => (t.builtin ? lookup(`option_${option}`, option) : option);
export const statusLabel = (s: string) => lookup(`status_${s || 'none'}`, s);
export const relationLabel = (t: string) => lookup(`relation_${t}`, t);
/** Aus Sicht des Ziels gelesen. */
export const relationInverse = (t: string) => lookup(`relation_${t}_inverse`, t);
export const mediumLabel = (medium: string) => lookup(`cable_medium_${medium}`, medium);
export const stageLabel = (stage: string) => lookup(`boot_stage_${stage}`, stage);
export const deviceLabel = (kind: string) => lookup(`option_${kind}`, kind);
export const displayLabel = (d: string) => lookup(`display_${d}`, d);
export const kindLabel = (k: string) => lookup(`kind_${k}`, k);
export const categoryLabel = (c: string) => lookup(`category_${c}`, c);

export const eventLabel = (e: string) => lookup(`event_${e.replace('.', '_')}`, e);
export const areaLabel = (a: string) => lookup(`area_${a}`, a);
export const levelLabel = (l: string) => lookup(`level_${l}`, l);
export const backupError = (e: string) => lookup(`backup_error_${e}`, e);
export const deliveryError = (e: string) => lookup(`delivery_${e}`, e);
export const deliveryOutcome = (d: Delivery) =>
	d.state === 'delivered' ? m.delivery_ok({ status: d.status }) : d.error ? `${deliveryError(d.error)}${d.status ? ` (${d.status})` : ''}` : m.delivery_waiting();
export const checkError = (e: string) => lookup(`check_error_${e}`, e);
/** Namen der Quellen, in der Reihenfolge der Auswahl. */
export const sourceKinds = { proxmox: 'Proxmox VE', unifi: 'UniFi', docker: 'Docker', opnsense: 'OPNsense', fritzbox: 'FRITZ!Box' } as const;
export const sourceError = (e: string) => lookup(`source_error_${e}`, checkError(e));
export const updateError = (e: string) => lookup(`updates_error_${e}`, checkError(e));
export const sourceHint = (code: string, count: number) => all[`source_hint_${code}`]?.({ count }) ?? code;
export const foundIssue = (code: string, value: string) => all[`found_issue_${code}`]?.({ value }) ?? code;
export const foundReason = (r: string) => lookup(`found_reason_${r}`, r);
export const secretRule = (r: string) => lookup(`secret_${r}`, r);
export const importWarning = (w: string) => lookup(`import_warn_${w}`, w);

export const fileCategories = ['image', 'pdf', 'office', 'config', 'script', 'log', 'archive', 'media', 'diagram', 'other'] as const;
export const fileCategoryLabel = (c: string) => lookup(`files_${c}`, c);

export function errorText(e: unknown): string {
	if (e instanceof ApiError) return lookup(`error_${e.code}`, m.error_internal());
	console.error(e);
	return m.error_internal();
}

export const fieldErrors = (e: unknown): Record<string, string> =>
	e instanceof ApiError
		? Object.fromEntries(Object.entries(e.fields).map(([k, code]) => [k, lookup(`invalid_${code}`, m.invalid_unknown())]))
		: {};
