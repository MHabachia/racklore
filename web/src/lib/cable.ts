import type { Cable, End } from './api/client.ts';

export const media = ['copper', 'fiber', 'dac', 'wifi'] as const;
export const speeds = [100, 1000, 2500, 5000, 10_000, 25_000, 40_000, 100_000] as const;

/** Beide Enden, vom Eintrag aus gesehen. */
export const seenFrom = (c: { a: End; b: End }, id: string): { own: End; peer: End } => (c.b.entryId === id ? { own: c.b, peer: c.a } : { own: c.a, peer: c.b });

export const vlansOf = (c: Pick<Cable, 'untagged' | 'tagged'>) => (c.untagged ? [c.untagged, ...c.tagged] : c.tagged);

/** Liest "10, 20, 30-32"; null bei allem, was keine VLAN-Liste ist. */
export function parseVlans(text: string): number[] | null {
	const out = new Set<number>();
	for (const part of text.split(/[\s,;]+(?![-–])/).filter(Boolean)) {
		const range = /^(\d{1,4})(?:\s*[-–]\s*(\d{1,4}))?$/.exec(part);
		if (!range) return null;
		const [from, to] = [Number(range[1]), Number(range[2] ?? range[1])];
		if (from < 1 || to > 4094 || to < from) return null;
		for (let id = from; id <= to; id++) out.add(id);
	}
	return [...out].sort((a, b) => a - b);
}

/** Fasst Nachbarn zusammen: 10, 20, 30–32 */
export function formatVlans(ids: readonly number[]): string {
	const runs: [number, number][] = [];
	for (const id of [...ids].sort((a, b) => a - b)) {
		const last = runs.at(-1);
		if (last && id === last[1] + 1) last[1] = id;
		else runs.push([id, id]);
	}
	return runs.map(([a, b]) => (a === b ? `${a}` : b === a + 1 ? `${a}, ${b}` : `${a}–${b}`)).join(', ');
}

export const formatSpeed = (mbit: number, locale: string) =>
	mbit >= 1000 ? `${(mbit / 1000).toLocaleString(locale, { maximumFractionDigits: 3 })} Gbit/s` : `${mbit} Mbit/s`;
