import type { Station, TopologyLink } from '#lib/api/client.ts';
import { vlansOf } from '../cable.ts';

/** Womit verbunden ist: Kabel, Funk oder unbekannt. */
export const ways = ['lan', 'wifi', 'unknown'] as const;
export type Way = (typeof ways)[number];
/** guessed: aus Notiz und Adresse abgeleitet, niemand hat es eingetragen. */
export interface Facts { way: Way; vlans: number[]; guessed: boolean }

/**
 * Ein eingetragenes Kabel gilt, wie es ist. Gefundene Verbindungen tragen weder Medium noch VLAN:
 * Das Medium steht in der Notiz der Quelle, das VLAN ergibt sich aus der Adresse des Endgeräts.
 */
export function factsOf(l: TopologyLink, station: (id: string) => Pick<Station, 'role' | 'vlans'> | undefined): Facts {
	if (!l.relation) return { way: l.medium === 'wifi' ? 'wifi' : 'lan', vlans: vlansOf(l), guessed: false };
	const via = /^(LAN|WLAN|Powerline)( \d{1,2})?$/.exec(l.note)?.[1];
	const end = [l.a, l.b].map((e) => station(e.entryId)).find((s) => s?.role === '' && s.vlans.length === 1);
	return { way: via === 'WLAN' ? 'wifi' : via ? 'lan' : 'unknown', vlans: end ? [...end.vlans] : [], guessed: true };
}
