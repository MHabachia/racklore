import type { Entry, EntryInput, EntryType } from './api/client.ts';
import { editableSize } from './format.ts';

/** Bearbeitbarer Inhalt eines Eintrags, so wie ihn das Speichern vollständig erwartet. */
export function toInput(e: Entry, type: EntryType | undefined): EntryInput {
	const fields = Object.fromEntries(
		(type?.fields ?? [])
			.filter((f) => f.kind !== 'interfaces' && f.kind !== 'ports')
			.map((f) => [f.key, f.kind === 'size' ? editableSize(e.fields[f.key] ?? '') : (e.fields[f.key] ?? '')])
	);
	return { title: e.title, status: e.status, icon: e.icon, body: e.body, fields, interfaces: structuredClone(e.interfaces), ports: structuredClone(e.ports), tags: [...e.tags] };
}

/** Inhalt für eine Kopie. Was ein Gerät eindeutig macht, bleibt leer, damit keine Konflikte entstehen. */
export function copyOf(e: Entry, type: EntryType | undefined, title: string, withBody: boolean): EntryInput {
	const copy = toInput(e, type);
	const own = new Set(e.interfaces.flatMap((n) => n.addresses.map((a) => a.split('/')[0])));
	if ('serial' in copy.fields) copy.fields.serial = '';
	return {
		...copy,
		title,
		status: 'planned',
		body: withBody ? copy.body : '',
		interfaces: copy.interfaces.filter((n) => n.name).map((n) => ({ ...n, mac: '', addresses: [] })),
		ports: copy.ports.map((p) => ({ ...p, bindIp: own.has(p.bindIp) ? '' : p.bindIp }))
	};
}
