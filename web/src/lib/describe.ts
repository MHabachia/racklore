import type { EntryInput, EntryType } from './api/client.ts';
import { fieldLabel, iconLabel, optionLabel, statusLabel } from './messages.ts';
import { m } from './paraglide/messages.js';

/** Eigenschaften als Zeilen, damit sie sich wie der Seitentext vergleichen lassen. */
export function describe(e: EntryInput, type: EntryType): string {
	const lines = [`${m.title()}: ${e.title}`, `${m.status()}: ${statusLabel(e.status)}`];
	if (e.icon) lines.push(`${m.type_icon()}: ${iconLabel(e.icon)}`);
	if (e.tags?.length) lines.push(`${m.tags()}: ${e.tags.join(', ')}`);
	for (const f of type.fields) {
		if (f.kind === 'interfaces')
			for (const n of e.interfaces) lines.push(`${fieldLabel(type, f)}: ${[n.name, n.mac, ...n.addresses].filter(Boolean).join(' ')}`);
		else if (f.kind === 'ports')
			for (const p of e.ports) lines.push(`${fieldLabel(type, f)}: ${[p.bindIp, p.hostPort, p.targetPort].filter(Boolean).join(':')}/${p.proto}`);
		else if (e.fields[f.key]) lines.push(`${fieldLabel(type, f)}: ${f.kind === 'select' ? optionLabel(type, e.fields[f.key]!) : e.fields[f.key]}`);
	}
	return lines.join('\n');
}
