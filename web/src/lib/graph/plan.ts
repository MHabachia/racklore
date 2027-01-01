import type { Station, TopologyLink } from '#lib/api/client.ts';
import type { Point } from './graph.ts';

export const CARD = { width: 176, height: 46, guest: 24 };
/** Ab so vielen Endgeräten an einem Anschlusspunkt fasst der Plan sie zusammen. */
export const BUNDLE = 25;
export const bundleKey = (id: string) => `bundle:${id}`;
const GAP = 22; // zwischen zwei Teilbäumen
const LANE = 4; // Abstand paralleler Leitungen
const DROP = 30; // Luft zwischen Gerät und dem, was darunter hängt
const ROW = 12;

/** Ein Gerät mit allem, was darauf läuft. */
export interface Card {
	station: Station;
	/** Sichtbare Gäste, eingerückt nach Tiefe. Router stehen immer da, weil Kabel an ihnen enden. */
	guests: { station: Station; depth: number }[];
	folded: number;
	/** Endgeräte, die nur an dieser Karte hängen. Sind es zu viele, stehen sie erst nach dem Aufklappen einzeln da. */
	bundle: number;
	height: number;
}
export interface Plan {
	cards: Card[];
	links: TopologyLink[];
	/** Zusammengefasstes Endgerät → Karte, an der es hängt. */
	bundled: Map<string, string>;
	/** Karte, auf der ein Eintrag zu sehen ist. */
	home: Map<string, string>;
	/** Übergeordnetes Gerät und Leitung dorthin. */
	parent: Map<string, Uplink>;
	/** Linke obere Ecke je Karte. */
	auto: Map<string, Point>;
}

interface Uplink {
	id: string;
	lane: number;
	/** Ab der zweiten Zeile führt die Leitung erst durch einen Kanal links am Block vorbei. */
	via?: { x: number; y: number };
}
const WIDE = 1700; // breitere Ebenen brechen in Zeilen um

const rank = (s: Station) => ({ internet: 0, router: 1, switch: 2, '': 3 })[s.role];

export function buildPlan(stations: readonly Station[], links: readonly TopologyLink[], open: ReadonlySet<string>): Plan {
	const byId = new Map(stations.map((s) => [s.id, s]));
	const home = new Map<string, string>();
	for (const s of stations) {
		const seen = new Set([s.id]);
		let at = s;
		for (let host = byId.get(at.hosts[0] ?? ''); host && !seen.has(host.id); host = byId.get(at.hosts[0] ?? '')) {
			seen.add(host.id);
			at = host;
		}
		home.set(s.id, at.id);
	}
	const guestsOf = Map.groupBy(stations.filter((s) => home.get(s.id) !== s.id), (s) => s.hosts[0]!);
	const all = stations.filter((s) => home.get(s.id) === s.id).map((station): Card => {
		const nested: { station: Station; depth: number }[] = [];
		const add = (id: string, depth: number) => {
			for (const g of guestsOf.get(id) ?? []) {
				if (home.get(g.id) !== station.id) continue;
				nested.push({ station: g, depth });
				add(g.id, depth + 1);
			}
		};
		add(station.id, 0);
		const guests = open.has(station.id) ? nested : nested.filter((g) => g.station.role === 'router').map((g) => ({ ...g, depth: 0 }));
		const folded = nested.length - guests.length;
		return { station, guests, folded, bundle: 0, height: CARD.height + guests.length * CARD.guest + (nested.length && (folded || open.has(station.id)) ? CARD.guest : 0) };
	});
	const bundled = new Map<string, string>();
	for (const [host, members] of crowds(all, links, home)) {
		const card = all.find((c) => c.station.id === host)!;
		card.bundle = members.length;
		card.height += CARD.guest;
		if (!open.has(bundleKey(host))) for (const id of members) bundled.set(id, host);
	}
	for (const [id, host] of bundled) home.set(id, host);
	const cards = all.filter((c) => !bundled.has(c.station.id));
	const kept = links.filter((l) => {
		const [a, b] = [home.get(l.a.entryId), home.get(l.b.entryId)];
		return a && b && a !== b;
	});
	const { parent, auto } = arrangeLevels(cards, kept, home);
	return { cards, links: kept, bundled, home, parent, auto };
}

/** Endgeräte ohne Gäste mit genau einem Nachbarn, sofern an ihm zu viele davon hängen. */
function crowds(cards: readonly Card[], links: readonly TopologyLink[], home: ReadonlyMap<string, string>): Map<string, string[]> {
	const near = new Map<string, Set<string>>();
	for (const l of links) {
		const [a, b] = [home.get(l.a.entryId), home.get(l.b.entryId)];
		if (!a || !b || a === b) continue;
		near.set(a, (near.get(a) ?? new Set()).add(b));
		near.set(b, (near.get(b) ?? new Set()).add(a));
	}
	const by = new Map<string, string[]>();
	for (const c of cards) {
		const [only, more] = near.get(c.station.id) ?? [];
		if (!only || more || c.station.role !== '' || c.guests.length || c.folded) continue;
		by.set(only, [...(by.get(only) ?? []), c.station.id]);
	}
	return new Map([...by].filter(([, members]) => members.length >= BUNDLE));
}

/** Ordnet vom Internet abwärts: Netzwerkgeräte nebeneinander, Endgeräte gestapelt unter ihrem Switch. */
function arrangeLevels(cards: Card[], links: readonly TopologyLink[], home: ReadonlyMap<string, string>) {
	const byId = new Map(cards.map((c) => [c.station.id, c]));
	const near = new Map<string, { id: string; guess: boolean }[]>(cards.map((c) => [c.station.id, []]));
	for (const l of links) {
		const [a, b] = [home.get(l.a.entryId)!, home.get(l.b.entryId)!];
		near.get(a)!.push({ id: b, guess: l.relation });
		near.get(b)!.push({ id: a, guess: l.relation });
	}
	// Bekannte Kabel gehen der bloßen Beziehung vor, Netzwerkgeräte den Endgeräten.
	const role = (id: string) => {
		const c = byId.get(id)!;
		return Math.min(rank(c.station), ...c.guests.map((g) => (g.station.role === 'router' ? 1 : 3)));
	};
	for (const list of near.values()) list.sort((x, y) => Number(x.guess) - Number(y.guess) || role(x.id) - role(y.id));

	const children = new Map<string, string[]>();
	const parentOf = new Map<string, string>();
	const seen = new Set<string>();
	const roots: string[] = [];
	const spread = (start: string[]) => {
		const queue = [...start];
		for (const id of start) seen.add(id);
		for (let i = 0; i < queue.length; i++) {
			for (const { id } of near.get(queue[i]!)!) {
				if (seen.has(id)) continue;
				seen.add(id);
				parentOf.set(id, queue[i]!);
				children.set(queue[i]!, [...(children.get(queue[i]!) ?? []), id]);
				queue.push(id);
			}
		}
		roots.push(...start);
	};
	const internet = cards.filter((c) => c.station.role === 'internet' && near.get(c.station.id)!.length).map((c) => c.station.id);
	if (internet.length) spread(internet);
	// Was nicht am Internet hängt, beginnt beim ranghöchsten Gerät seiner Gruppe.
	const rest = cards.filter((c) => near.get(c.station.id)!.length).map((c) => c.station.id)
		.sort((a, b) => role(a) - role(b) || near.get(b)!.length - near.get(a)!.length);
	for (const id of rest) if (!seen.has(id)) spread([id]);

	const auto = new Map<string, Point>();
	const parent = new Map<string, Uplink>();
	const inner = (id: string) => role(id) < 3 || children.has(id);
	interface Size { width: number; height: number }
	const sizes = new Map<string, Size>();
	const block = (ids: string[]) => {
		const columns = Math.min(8, Math.max(1, Math.ceil(Math.sqrt(ids.length / 1.6))));
		const rows = Math.ceil(ids.length / columns);
		const gutter = 14 + rows * LANE;
		return { columns, rows, gutter, width: columns * (CARD.width + gutter) + (columns - 1) * ROW };
	};
	interface Part { nets: string; leaves: string[]; width: number; height: number }
	interface Layout { rows: { parts: Part[]; width: number; height: number; drop: number }[]; channel: number }
	const layouts = new Map<string, Layout>();
	const netsOf = (id: string) => (children.get(id) ?? []).filter(inner);
	// Von unten nach oben messen, ohne Rekursion: Eine lange Kette von Switches darf den Stapel nicht sprengen.
	const order: string[] = [...roots];
	for (let i = 0; i < order.length; i++) order.push(...netsOf(order[i]!));
	const leavesHeight = (ids: string[], columns: number) => {
		const heights = Array<number>(columns).fill(0);
		ids.forEach((id, i) => (heights[i % columns]! += byId.get(id)!.height + ROW));
		return Math.max(0, ...heights);
	};
	const spanOf = (parts: Part[]) => parts.reduce((sum, p) => sum + p.width + GAP, -GAP);
	for (const id of order.toReversed()) {
		const nets = netsOf(id);
		const leaves = (children.get(id) ?? []).filter((c) => !inner(c));
		const b = block(leaves);
		const parts: Part[] = nets.map((n) => ({ nets: n, leaves: [], ...sizes.get(n)! }));
		if (leaves.length) parts.push({ nets: '', leaves, width: b.width, height: leavesHeight(leaves, b.columns) });
		const total = parts.reduce((sum, p) => sum + (p.width + GAP) * (p.height + DROP), 0);
		const limit = spanOf(parts) <= WIDE ? Infinity : Math.max(WIDE, Math.sqrt(total * 1.8), ...parts.map((p) => p.width));
		const rows: Part[][] = [];
		for (const part of parts) {
			const row = rows.at(-1);
			if (row && spanOf([...row, part]) <= limit) row.push(part);
			else rows.push([part]);
		}
		const lines = (row: Part[]) => row.reduce((sum, p) => sum + Math.max(1, p.leaves.length), 0);
		const layout: Layout = {
			channel: rows.length > 1 ? GAP + rows.slice(1).reduce((sum, r) => sum + lines(r), 0) * LANE : 0,
			rows: rows.map((row, i) => ({ parts: row, width: spanOf(row), height: Math.max(...row.map((p) => p.height)), drop: DROP + (i ? lines(row) : (children.get(id) ?? []).length) * LANE }))
		};
		layouts.set(id, layout);
		sizes.set(id, {
			width: Math.max(CARD.width, layout.channel + Math.max(0, ...layout.rows.map((r) => r.width))),
			height: byId.get(id)!.height + layout.rows.reduce((sum, r) => sum + r.drop + r.height, 0)
		});
	}
	const corner = new Map<string, Point>();
	// Gruppen ohne Verbindung zueinander füllen Zeilen, sonst würde der Plan ein schmales Band.
	const area = roots.reduce((sum, id) => sum + sizes.get(id)!.width * sizes.get(id)!.height, 0);
	const widest = Math.max(4 * (CARD.width + GAP), Math.sqrt(area * 1.8), ...roots.map((id) => sizes.get(id)!.width));
	let left = 0;
	let line = 0;
	let tallest = 0;
	for (const id of roots) {
		const { width, height } = sizes.get(id)!;
		if (left && left + width > widest) {
			line += tallest + 3 * GAP;
			left = tallest = 0;
		}
		corner.set(id, { x: left, y: line });
		left += width + 3 * GAP;
		tallest = Math.max(tallest, height);
	}
	for (const id of order) {
		const at = corner.get(id)!;
		const { width } = sizes.get(id)!;
		auto.set(id, { x: at.x + (width - CARD.width) / 2, y: at.y });
		const { rows, channel } = layouts.get(id)!;
		let top = at.y + byId.get(id)!.height;
		let lane = 0;
		rows.forEach((row, r) => {
			let bus = top + DROP / 2;
			top += row.drop;
			let x = at.x + channel + (width - channel - row.width) / 2;
			let detour = 0;
			const link = (child: string) => {
				const via = r ? { x: at.x + channel - GAP / 2 - (lane - firstRow) * LANE, y: bus + detour++ * LANE } : undefined;
				parent.set(child, { id, lane: lane++, ...(via && { via }) });
			};
			const firstRow = rows[0]!.parts.reduce((sum, p) => sum + Math.max(1, p.leaves.length), 0);
			for (const part of row.parts) {
				if (part.nets) {
					corner.set(part.nets, { x, y: top });
					link(part.nets);
				} else {
					const b = block(part.leaves);
					const y = Array<number>(b.columns).fill(top);
					for (const [i, leaf] of part.leaves.entries()) {
						const column = i % b.columns;
						auto.set(leaf, { x: x + b.gutter + column * (CARD.width + b.gutter + ROW), y: y[column]! });
						y[column]! += byId.get(leaf)!.height + ROW;
						link(leaf);
					}
				}
				x += part.width + GAP;
			}
			top += row.height;
		});
	}
	// Netzwerkgeräte ohne Kabel stehen darunter, damit man sieht, was noch fehlt.
	const lonely = cards.filter((c) => !auto.has(c.station.id)).toSorted((a, b) => rank(a.station) - rank(b.station) || a.station.title.localeCompare(b.station.title));
	const bottom = Math.max(0, ...[...auto].map(([id, p]) => p.y + byId.get(id)!.height + 3 * GAP));
	const perRow = Math.max(4, Math.floor(widest / (CARD.width + GAP)));
	let rowTop = bottom;
	for (let i = 0; i < lonely.length; i += perRow) {
		const row = lonely.slice(i, i + perRow);
		row.forEach((c, k) => auto.set(c.station.id, { x: k * (CARD.width + GAP), y: rowTop }));
		rowTop += Math.max(...row.map((c) => c.height)) + GAP;
	}
	return { parent, auto };
}

/**
 * Gespeicherte Plätze gehen vor. Was danach dazukommt, steht bei seinem übergeordneten Gerät, auch wenn dieses verschoben ist,
 * und rückt nach unten, bis nichts verdeckt ist.
 */
export function place(plan: Plan, saved: ReadonlyMap<string, Point>): Map<string, Point> {
	const out = new Map<string, Point>();
	for (const id of plan.auto.keys()) if (saved.has(id)) out.set(id, saved.get(id)!);
	if (!out.size) return new Map(plan.auto);
	if (out.size === plan.auto.size) return out;
	const height = new Map(plan.cards.map((c) => [c.station.id, c.height]));
	// Übergeordnete stehen in auto immer vor ihren Kindern.
	const broods = Map.groupBy([...plan.auto.keys()].filter((id) => !out.has(id)), (id) => plan.parent.get(id)?.id ?? '');
	for (const [parent, ids] of broods) {
		const [from, to] = [plan.auto.get(parent), out.get(parent)];
		const at = ids.map((id) => {
			const p = plan.auto.get(id)!;
			return { id, x: p.x + (from && to ? to.x - from.x : 0), y: p.y + (from && to ? to.y - from.y : 0), h: height.get(id)! };
		});
		const others = [...out].map(([id, p]) => ({ ...p, h: height.get(id)! }));
		for (let down = Infinity; down; ) {
			down = 0;
			for (const a of at) for (const b of others) if (Math.abs(a.x - b.x) < CARD.width && a.y < b.y + b.h && b.y < a.y + a.h) down = Math.max(down, b.y + b.h + ROW - a.y);
			for (const a of at) a.y += down;
		}
		for (const { id, x, y } of at) out.set(id, { x, y });
	}
	return out;
}

export interface Wire { link: TopologyLink; path: string; label: Point }

/** Leitungen als Pfade. Mehrere Kabel zwischen denselben Geräten laufen nebeneinander. */
export function wires(plan: Plan, positions: ReadonlyMap<string, Point>): Wire[] {
	const cards = new Map(plan.cards.map((c) => [c.station.id, c]));
	const pairs = new Map<string, number>();
	const brood = new Map<string, number>();
	for (const { id } of plan.parent.values()) brood.set(id, (brood.get(id) ?? 0) + 1);
	return plan.links.map((link) => {
		const a = plan.home.get(link.a.entryId)!;
		const b = plan.home.get(link.b.entryId)!;
		const key = a < b ? `${a} ${b}` : `${b} ${a}`;
		const twin = pairs.get(key) ?? 0;
		pairs.set(key, twin + 1);
		const child = plan.parent.get(b)?.id === a ? b : plan.parent.get(a)?.id === b ? a : '';
		const top = child ? (child === a ? b : a) : positions.get(a)!.y <= positions.get(b)!.y ? a : b;
		const low = top === a ? b : a;
		const [p, q] = [positions.get(top)!, positions.get(low)!];
		const bottom = p.y + cards.get(top)!.height;
		const { lane, via } = child ? plan.parent.get(child)! : { lane: 0, via: undefined };
		const shift = twin * LANE;
		if (via) {
			// Der Kanal gilt nur, solange beide Geräte noch so zueinander stehen, wie der Plan sie angeordnet hat.
			const [p0, q0] = [plan.auto.get(top)!, plan.auto.get(low)!];
			const move = { x: p.x - p0.x, y: p.y - p0.y };
			if (Math.abs(q.x - q0.x - move.x) > 1 || Math.abs(q.y - q0.y - move.y) > 1) return { link, ...bow(p, bottom, q, shift, cards.get(low)!.height) };
			return { link, ...elbow(p, bottom, q, lane, shift, cards.get(low)!, brood, brood.get(top) ?? 1, { x: via.x + move.x, y: via.y + move.y }) };
		}
		if (child && q.y - bottom >= DROP / 2 + (lane + twin) * LANE) return { link, ...elbow(p, bottom, q, lane, shift, cards.get(low)!, brood, brood.get(top) ?? 1) };
		return { link, ...bow(p, bottom, q, shift, cards.get(low)!.height) };
	});
}

function elbow(p: Point, bottom: number, q: Point, lane: number, shift: number, low: Card, brood: ReadonlyMap<string, number>, siblings: number, via?: Point) {
	const from = p.x + CARD.width / 2 + Math.max(-70, Math.min(70, (lane - (siblings - 1) / 2) * LANE)) + shift;
	const first = bottom + DROP / 2 + lane * LANE + shift;
	const y = via ? via.y + shift : first;
	const start = via ? `M${from} ${bottom}V${first}H${via.x - shift}V${y}` : `M${from} ${bottom}V${y}`;
	const stacked = low.station.role === '' && !brood.has(low.station.id) && !low.guests.some((g) => g.station.role === 'router');
	if (!stacked) {
		const to = q.x + CARD.width / 2 + shift;
		return { path: `${start}H${to}V${q.y}`, label: { x: to, y: (y + q.y) / 2 } };
	}
	const side = q.x - 8 - (lane % 12) * LANE * 0.5 - shift;
	const into = q.y + CARD.height / 2 + shift;
	return { path: `${start}H${side}V${into}H${q.x}`, label: { x: q.x + 24, y: q.y - 6 } }; // über der Karte, sonst verdeckt der Text ihr Symbol
}

function bow(p: Point, bottom: number, q: Point, shift: number, lowHeight: number) {
	if (q.y > bottom + 8) {
		const [x1, x2] = [p.x + CARD.width / 2 + 30 + shift, q.x + CARD.width / 2 + 30 + shift];
		const bend = Math.max(24, (q.y - bottom) / 2);
		return { path: `M${x1} ${bottom}C${x1} ${bottom + bend} ${x2} ${q.y - bend} ${x2} ${q.y}`, label: { x: (x1 + x2) / 2, y: (bottom + q.y) / 2 } };
	}
	// Auf gleicher Höhe unten herum, damit die Leitung nicht hinter den Karten verschwindet.
	const [x1, x2] = [p.x + CARD.width / 2 + shift, q.x + CARD.width / 2 + shift];
	const deep = Math.max(bottom, q.y + lowHeight) + 34 + shift;
	return { path: `M${x1} ${bottom}C${x1} ${deep} ${x2} ${deep} ${x2} ${q.y + lowHeight}`, label: { x: (x1 + x2) / 2, y: deep - 10 } };
}

export interface Box { x: number; y: number; width: number; height: number }
export function bounds(plan: Plan, positions: ReadonlyMap<string, Point>, margin = 40): Box {
	if (!plan.cards.length) return { x: 0, y: 0, width: 400, height: 300 };
	const at = plan.cards.map((c) => ({ ...positions.get(c.station.id)!, height: c.height }));
	const x = Math.min(...at.map((p) => p.x)) - margin;
	const y = Math.min(...at.map((p) => p.y)) - margin;
	return { x, y, width: Math.max(...at.map((p) => p.x)) + CARD.width + margin - x, height: Math.max(...at.map((p) => p.y + p.height)) + margin - y };
}

/** Kürzt für eine Zeile der Karte. SVG kennt keinen eigenen Umbruch. */
export const clip = (text: string, limit: number) => (text.length > limit ? `${text.slice(0, limit - 1).trimEnd()}…` : text);
