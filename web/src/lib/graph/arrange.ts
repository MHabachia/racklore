import type { Point } from './graph.ts';
import type { Box, Plan } from './plan.ts';

/** Raster beim Verschieben, in den Maßen des Plans. */
export const GRID = 8;
const LEAST = 16; // Abstand, den Ausrichten und Verteilen mindestens lassen
const LIMIT = 200; // so viele Schritte merkt sich „Rückgängig“

export const snap = (p: Point): Point => ({ x: Math.round(p.x / GRID) * GRID, y: Math.round(p.y / GRID) * GRID });

export type Layout = 'column' | 'row' | 'spread-x' | 'spread-y';

/** Stellt Karten untereinander oder nebeneinander, oder gleicht ihre Abstände an. Die äußerste Karte bleibt stehen. */
export function align(how: Layout, plan: Plan, positions: ReadonlyMap<string, Point>, ids: ReadonlySet<string>): Map<string, Point> {
	const cards = plan.cards.filter((c) => ids.has(c.station.id)).map((c) => ({ id: c.station.id, width: c.width, height: c.height, ...positions.get(c.station.id)! }));
	if (cards.length < 2) return new Map();
	const across = how === 'row' || how === 'spread-x';
	const axis = across ? 'x' : 'y';
	const length = (c: { width: number; height: number }) => (across ? c.width : c.height);
	cards.sort((a, b) => a[axis] - b[axis] || (across ? a.y - b.y : a.x - b.x));
	if (how === 'row' || how === 'column') {
		const fixed = across ? 'y' : 'x';
		const edge = Math.min(...cards.map((c) => c[fixed]));
		for (const c of cards) c[fixed] = edge;
		// Auf einer Linie dürfen sich Karten nicht verdecken.
		for (let i = 1; i < cards.length; i++) cards[i]![axis] = Math.max(cards[i]![axis], cards[i - 1]![axis] + length(cards[i - 1]!) + LEAST);
	} else {
		const last = cards.at(-1)!;
		const room = last[axis] - cards[0]![axis] - cards.slice(0, -1).reduce((sum, c) => sum + length(c), 0);
		const gap = Math.max(LEAST, room / (cards.length - 1));
		for (let i = 1; i < cards.length; i++) cards[i]![axis] = cards[i - 1]![axis] + length(cards[i - 1]!) + gap;
	}
	return new Map(cards.map((c) => [c.id, { x: Math.round(c.x), y: Math.round(c.y) }]));
}

/** Karten, die das Rechteck berührt. */
export const inside = (plan: Plan, positions: ReadonlyMap<string, Point>, box: Box): string[] =>
	plan.cards.filter((c) => {
		const p = positions.get(c.station.id)!;
		return p.x < box.x + box.width && p.x + c.width > box.x && p.y < box.y + box.height && p.y + c.height > box.y;
	}).map((c) => c.station.id);

/** Stände einer Anordnung zum Vor- und Zurückgehen. */
export class Steps<T> {
	readonly past: readonly T[];
	readonly future: readonly T[];
	constructor(past: readonly T[] = [], future: readonly T[] = []) {
		this.past = past;
		this.future = future;
	}
	get touched(): boolean { return this.past.length + this.future.length > 0; }
	push(before: T): Steps<T> { return new Steps([...this.past, before].slice(-LIMIT)); }
	/** Liefert den Stand davor und die neue Geschichte; ohne Schritt null. */
	undo(now: T): { value: T; steps: Steps<T> } | null {
		return this.past.length ? { value: this.past.at(-1)!, steps: new Steps(this.past.slice(0, -1), [...this.future, now]) } : null;
	}
	redo(now: T): { value: T; steps: Steps<T> } | null {
		return this.future.length ? { value: this.future.at(-1)!, steps: new Steps([...this.past, now], this.future.slice(0, -1)) } : null;
	}
}
