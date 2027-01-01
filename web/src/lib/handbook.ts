import type { Address, Handbook, HandbookEntry, Reservation } from './api/client.ts';
import { formatSpeed, formatVlans } from './cable.ts';
import { formatDate, formatMoment, formatSize } from './format.ts';
import { demote, mdTable, plain } from './markdown.ts';
import { deviceLabel, fieldLabel, mediumLabel, optionLabel, stageLabel, statusLabel, typeName } from './messages.ts';
import { parseIPv4 } from './network.ts';
import { m } from './paraglide/messages.js';
import { getLocale } from './paraglide/runtime.js';
import { workspace } from './workspace.svelte.ts';

export const chapters = ['boot', 'plan', 'addresses', 'devices', 'services', 'outages', 'guides'] as const;
export type Chapter = (typeof chapters)[number];
export const chapterTitle: Record<Chapter, () => string> = {
	boot: m.boot, plan: m.plan, addresses: m.handbook_addresses, devices: m.handbook_devices, services: m.handbook_services, outages: m.handbook_outages, guides: m.handbook_guides
};

/** Seite und Markdown-Datei zeigen dieselben Tabellen. */
export interface Table { head: string[]; rows: string[][] }

const listed = (parts: (string | false | undefined)[]) => parts.filter(Boolean).join(', ');
/** Alles außer "Aktiv" ist im Notfall wichtig. */
const named = (e: { title: string; status: string }) => (e.status && e.status !== 'active' ? `${e.title} (${statusLabel(e.status)})` : e.title);
const titleOf = (id: string) => workspace.byId.get(id)?.title ?? m.no_access();

function kind(e: HandbookEntry): string {
	const type = workspace.typeById.get(e.typeId);
	return e.fields.device_type ? deviceLabel(e.fields.device_type) : type ? typeName(type) : '';
}

function facts(e: HandbookEntry, skip: readonly string[] = []): string {
	const type = workspace.typeById.get(e.typeId);
	return listed((type?.fields ?? []).map((f) => {
		const value = e.fields[f.key];
		if (!value || f.key === 'device_type' || skip.includes(f.key)) return '';
		const text = f.kind === 'size' ? formatSize(Number(value), getLocale())
			: f.kind === 'date' ? formatDate(value, getLocale())
			: f.kind === 'bool' ? (value === 'true' ? m.yes() : m.no())
			: f.kind === 'select' ? optionLabel(type!, value)
			: f.kind === 'ref' ? titleOf(value)
			: value;
		return `${fieldLabel(type!, f)}: ${text}`;
	}));
}

const place = (p: HandbookEntry['place']) => (p ? `${p.rack}${p.location ? ` (${p.location})` : ''}, ${m.rack_position({ unit: p.unit, height: p.height })}` : '');

/** Eine Spalte, die überall leer wäre, kostet auf Papier nur Platz. */
function compact(head: string[], rows: string[][]): Table {
	const keep = head.map((_, i) => i === 0 || rows.some((r) => r[i]));
	const pick = (r: string[]) => r.filter((_, i) => keep[i]);
	return { head: pick(head), rows: rows.map(pick) };
}

export const deviceTable = (b: Handbook): Table => compact(
	[m.title(), m.type(), m.column_addresses(), 'MAC', m.handbook_place(), m.handbook_facts()],
	b.devices.map((e) => [named(e), kind(e), e.addresses.join(', '), e.macs.join(', '), place(e.place), listed([facts(e), e.ports.length > 0 && `${m.column_ports()}: ${e.ports.join(', ')}`])])
);

export const serviceTable = (b: Handbook): Table => compact(
	[m.title(), m.type(), m.column_addresses(), 'MAC', m.column_ports(), m.handbook_runs_on(), m.handbook_facts()],
	b.services.map((e) => [named(e), kind(e), listed([...e.addresses, e.fields.url]), e.macs.join(', '), e.ports.join(', '), e.hosts.map(titleOf).join(', '), facts(e, ['url'])])
);

export function cableTable(b: Handbook): Table {
	const names = new Map(b.topology.stations.map((s) => [s.id, s.title]));
	return compact(
		[m.cable_from(), m.handbook_port(), m.cable_to(), m.handbook_port(), 'VLAN', m.handbook_facts()],
		b.topology.links.map((l) => [
			names.get(l.a.entryId) ?? '', l.a.port, names.get(l.b.entryId) ?? '', l.b.port,
			listed([l.untagged > 0 && String(l.untagged), l.tagged.length > 0 && m.cable_vlan_tagged({ ids: formatVlans(l.tagged) })]),
			listed([l.relation && m.plan_relation_only(), l.medium && mediumLabel(l.medium), l.speed > 0 && formatSpeed(l.speed, getLocale()), l.label, l.note])
		])
	);
}

export interface NetworkChapter { id: string; title: string; facts: string; table: Table }

export function networkTables(b: Handbook): NetworkChapter[] {
	const head = [m.reserve_ip(), m.handbook_entry(), m.handbook_interface()];
	const rows = (addresses: Address[], reserved: Reservation[] = []) =>
		[
			...addresses.map((a) => [a.ip, a.duplicate ? `${named(a.entry)}, ${m.network_duplicate()}` : named(a.entry), a.interface]),
			...reserved.map((r) => [r.ip, m.handbook_reserved({ purpose: r.purpose }), ''])
		].sort((x, y) => (parseIPv4(x[0]!) ?? Infinity) - (parseIPv4(y[0]!) ?? Infinity) || 0); // zweimal IPv6 ergibt NaN: Reihenfolge des Servers behalten
	return [
		...b.networks.networks.map((n) => ({
			id: n.entry.id, title: n.entry.title,
			facts: listed([n.vlan && m.network_vlan({ id: n.vlan }), n.cidr, n.gateway && `${m.network_gateway()} ${n.gateway}`, n.dhcpRange && `${m.network_dhcp()} ${n.dhcpRange}`]),
			table: compact(head, rows(n.addresses, n.reservations))
		})),
		...(b.networks.other.length ? [{ id: 'other', title: m.network_other(), facts: '', table: compact(head, rows(b.networks.other)) }] : [])
	];
}

const effects = [['outage', m.impact_outage], ['unreachable', m.impact_unreachable], ['disconnected', m.impact_disconnected], ['unclear', m.impact_unclear], ['backup', m.impact_backup]] as const;

export function outageList(b: Handbook) {
	const affected = b.outages.map((o) => ({
		id: o.entry.id, title: o.entry.title, hidden: o.hidden,
		effects: effects.flatMap(([effect, label]) => {
			const titles = o.steps.filter((s) => s.effect === effect).map((s) => s.title);
			return titles.length ? [{ label: label(), titles: titles.join(', ') }] : [];
		})
	}));
	const calm = affected.filter((o) => !o.effects.length && !o.hidden).map((o) => o.title);
	const unplaced = Math.max(0, ...b.outages.map((o) => o.unplaced));
	const notes = !b.outages.length ? [m.handbook_outages_empty()]
		: [m.impact_note(), ...(b.outages.some((o) => !o.cabled) ? [m.impact_uncabled()] : unplaced ? [m.impact_unplaced({ count: unplaced })] : [])];
	return { notes, affected: affected.filter((o) => o.effects.length || o.hidden), calm: calm.length ? m.handbook_outages_calm({ names: calm.join(', ') }) : '' };
}

export const asOf = (b: Handbook) => m.handbook_as_of({ when: formatMoment(b.createdAt, getLocale()), name: workspace.user?.displayName ?? '' });

export function handbookMarkdown(b: Handbook, chosen: ReadonlySet<Chapter>): string {
	const table = (t: Table, empty: string) => (t.rows.length ? mdTable(t.head, t.rows) : empty);
	const steps = b.boot.steps;
	const names = new Map(steps.flatMap((s) => s.items.map((i) => [i.entry.id, i.entry.title])));
	const text: Record<Chapter, () => string[]> = {
		boot: () => [
			steps.length ? m.boot_text() : m.boot_empty(),
			...(b.boot.incomplete ? [m.boot_incomplete()] : []),
			steps.map((s, i) => [
				`${i + 1}. **${plain(steps[i - 1]?.stage === s.stage ? m.boot_then({ stage: stageLabel(s.stage) }) : stageLabel(s.stage))}**${s.circular ? ` ${m.boot_circular()}` : ''}`,
				...s.items.map((x) => {
					const waits = x.waitsFor.map((id) => names.get(id) ?? workspace.byId.get(id)?.title).filter(Boolean).join(', ');
					return `    - ${plain(x.entry.title)}${waits ? ` (${plain(m.boot_waits({ names: waits }))})` : ''}`;
				})
			].join('\n')).join('\n')
		],
		plan: () => [table(cableTable(b), m.cables_none())],
		addresses: () => {
			const all = networkTables(b);
			return all.length ? all.flatMap((n) => [`### ${plain(n.title)}`, plain(n.facts), table(n.table, m.network_no_addresses())]) : [m.network_empty()];
		},
		devices: () => [table(deviceTable(b), m.handbook_devices_empty())],
		services: () => [table(serviceTable(b), m.handbook_services_empty())],
		outages: () => {
			const o = outageList(b);
			return [
				...o.notes,
				...o.affected.flatMap((x) => [`### ${plain(x.title)}`, x.effects.map((e) => `- **${e.label}:** ${plain(e.titles)}`).join('\n'), x.hidden ? m.impact_hidden({ count: x.hidden }) : '']),
				plain(o.calm)
			];
		},
		guides: () => (b.guides.length ? b.guides.flatMap((g) => [`### ${plain(g.title)}`, demote(g.markdown.trim(), 3)]) : [m.handbook_guides_empty()])
	};
	return [
		`# ${m.handbook()}`,
		plain(asOf(b)),
		m.handbook_private(),
		...(b.incomplete ? [`**${m.handbook_incomplete()}**`] : []),
		...chapters.filter((c) => chosen.has(c)).flatMap((c) => [`## ${chapterTitle[c]()}`, ...text[c]()])
	].filter(Boolean).join('\n\n') + '\n';
}
