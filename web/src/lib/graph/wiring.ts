import type { Topology, TopologyLink } from '#lib/api/client.ts';
import { m } from '#lib/paraglide/messages.js';
import { factsOf, ways, type Way } from './facts.ts';

const COLORS = 8;
/** So viele VLANs zeigt eine Leitung als Streifen und im Schild einzeln. */
const STRIPES = 4;

export interface Stripe { color: string; pale: boolean }
export interface LinkLook { way: Way; stripes: Stripe[]; vlans: { text: string; color: string; pale: boolean }[]; dim: boolean }

export const wayLabel = (way: Way) => ({ lan: m.plan_way_lan, wifi: m.plan_way_wifi, unknown: m.plan_way_unknown })[way]();

/** Farben und Namen der VLANs im Netzplan, auf dem Bildschirm und auf Papier gleich. */
export function vlanWiring({ vlans, links, stations }: Pick<Topology, 'vlans' | 'links' | 'stations'>) {
	const titles = new Map(vlans.map((v) => [v.id, v.title]));
	const byId = new Map(stations.map((s) => [s.id, s]));
	const facts = new Map(links.map((l) => [l.id, factsOf(l, (id) => byId.get(id))]));
	const used = [...new Set([...facts.values()].flatMap((f) => f.vlans))].sort((a, b) => a - b);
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
		color,
		none: 'var(--rel-connected_to)',
		ways: ways.filter((w) => [...facts.values()].some((f) => f.way === w)),
		facts: (l: TopologyLink) => facts.get(l.id)!,
		/** hot: Dieses VLAN tritt hervor, 0 = keines. */
		look(l: TopologyLink, hot = 0): LinkLook {
			const { way, vlans: ids } = facts.get(l.id)!;
			// Das hervorgehobene VLAN darf nicht hinter „+3“ verschwinden.
			const order = hot && ids.includes(hot) ? [hot, ...ids.filter((v) => v !== hot)] : ids;
			const shown = order.slice(0, STRIPES).map((v) => ({ text: String(v), color: color(v), pale: !!hot && v !== hot }));
			const rest = ids.length - shown.length;
			return {
				way, stripes: shown.length ? shown : [{ color: 'var(--rel-connected_to)', pale: false }],
				vlans: rest ? [...shown, { text: `+${rest}`, color: 'var(--muted)', pale: false }] : shown,
				dim: !!hot && !ids.includes(hot)
			};
		}
	};
}
