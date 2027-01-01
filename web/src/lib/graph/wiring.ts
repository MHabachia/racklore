import type { Topology, TopologyLink } from '#lib/api/client.ts';
import { vlansOf } from '#lib/cable.ts';
import { m } from '#lib/paraglide/messages.js';

const COLORS = 8;

/** Farben und Namen der VLANs im Netzplan, auf dem Bildschirm und auf Papier gleich. */
export function vlanWiring(vlans: Topology['vlans'], links: readonly TopologyLink[]) {
	const titles = new Map(vlans.map((v) => [v.id, v.title]));
	const used = [...new Set(links.flatMap(vlansOf))].sort((a, b) => a - b);
	const color = (id: number) => {
		const i = used.indexOf(id);
		return i < COLORS ? `var(--wire-${i + 1})` : 'var(--muted)';
	};
	const name = (id: number) => {
		const title = titles.get(id);
		return title ? (title.includes(String(id)) ? title : `${id} ${title}`) : m.cable_vlan_untagged({ id });
	};
	return {
		used,
		name,
		look(l: TopologyLink) {
			const ids = vlansOf(l);
			return { color: !ids.length ? 'var(--rel-connected_to)' : ids.length > 1 ? 'var(--text)' : color(ids[0]!), width: ids.length > 1 ? 3 : 2 };
		},
		legend: [
			...used.slice(0, COLORS).map((v) => ({ color: color(v), text: name(v), wide: false })),
			...(used.length > COLORS ? [{ color: 'var(--muted)', text: m.plan_vlan_other(), wide: false }] : []),
			...(links.some((l) => vlansOf(l).length > 1) ? [{ color: 'var(--text)', text: m.plan_vlan_many(), wide: true }] : [])
		]
	};
}
