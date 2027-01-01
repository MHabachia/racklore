import type { EntryType, Proposal } from './api/client.ts';
import { formatSize } from './format.ts';
import { fieldLabel, optionLabel } from './messages.ts';
import { m } from './paraglide/messages.js';

/** Zwischen diesen Arten darf man beim Übernehmen wählen, denn die Quellen raten sie zum Teil nur. */
export const machineTypes = ['host', 'vm', 'lxc', 'device'];

export function matches(p: Pick<Proposal, 'title' | 'ips' | 'macs' | 'detail' | 'vendor' | 'on'>, query: string): boolean {
	const text = [p.title, p.detail, p.vendor, p.on, ...p.ips, ...p.macs].join(' ').toLowerCase();
	return query.toLowerCase().split(/\s+/).every((w) => text.includes(w));
}

/** Beschriftung und lesbarer Wert einer abweichenden Angabe. */
export function describeFound(type: EntryType | undefined, key: string, found: string, locale: string): { label: string; value: string } {
	if (key === 'ports') return { label: m.ports_label(), value: found };
	if (key.startsWith('nic:')) {
		const mac = key.slice(4);
		return { label: mac ? m.nic_label({ mac }) : m.nic_label_plain(), value: found };
	}
	const field = type?.fields.find((f) => f.key === key);
	if (!type || !field) return { label: key, value: found };
	const value = field.kind === 'size' ? formatSize(Number(found), locale) : field.kind === 'select' ? optionLabel(type, found) : found;
	return { label: fieldLabel(type, field), value };
}
