import type { Station, TopologyLink } from '#lib/api/client.ts';
import type { Point } from './graph.ts';
import { DISC, jackWidth, lookOf, ROWS, SIZE, STRIP, SWITCH_MAX, type Look } from './shapes.ts';

/** Ab so vielen Endgeräten an einem Anschlusspunkt fasst der Plan sie zusammen. */
export const BUNDLE = 25;
export const bundleKey = (id: string) => `bundle:${id}`;
const GAP = 30; // zwischen zwei Teilbäumen
const LANE = 5; // engster Abstand paralleler Leitungen
const TOP = 22; // Luft unter den Buchsen
const TAIL = 48; // Platz über einem Gerät für Buchse und Schild
const ROW = 14;
const TAG = 42; // Platz für das Schild links neben einem gestapelten Endgerät
const STACK = 6; // ab mehr Endgeräten an einem Gerät stehen sie gestapelt
const PORT = 8; // so viele Zeichen passen auf eine Buchse

/** Wenige Leitungen laufen mit Abstand, viele rücken zusammen. */
const spacing = (count: number) => Math.max(LANE, Math.min(12, 72 / Math.max(1, count)));
const nameOfPort = (port: string) => clip(port.trim(), PORT);
/** Beschriftung beider Enden. Bei gefundenen Verbindungen nennt die Notiz der Quelle den Anschluss am übergeordneten Gerät. */
export const portsOf = (l: TopologyLink): { a: string; b: string } =>
	l.relation ? { a: '', b: /^LAN \d{1,2}$/.test(l.note) ? l.note : '' } : { a: nameOfPort(l.a.port), b: nameOfPort(l.b.port) };

/** Ein Gerät mit allem, was darauf läuft. */
export interface Card {
	station: Station;
	/** Sichtbare Gäste, eingerückt nach Tiefe. Router stehen immer da, weil Kabel an ihnen enden. */
	guests: { station: Station; depth: number }[];
	folded: number;
	/** Status der zugeklappten Gäste, Auffälliges zuerst. */
	lamps: string[];
	/** Endgeräte, die nur an dieser Karte hängen. Sind es zu viele, stehen sie erst nach dem Aufklappen einzeln da. */
	bundle: number;
	look: Look;
	width: number;
	/** Höhe ohne Gäste. Darunter folgen die Zeilen. */
	head: number;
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
	/** Ab der zweiten Zeile führt die Leitung erst durch einen Kanal links am Block vorbei. */
	via?: Point;
	/** Gestapelte Endgeräte erreicht die Leitung von links. Hier läuft sie abwärts. */
	side?: number;
}
const WIDE = 2300; // breitere Ebenen brechen in Zeilen um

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
		const shown = new Set(guests.map((g) => g.station.id));
		const lamps = nested.filter((g) => !shown.has(g.station.id)).map((g) => g.station.status).filter(Boolean).sort((a, b) => Number(a === 'active') - Number(b === 'active'));
		const look = lookOf(station, nested.length > 0);
		const { width, height: head } = SIZE[look];
		return { station, guests, folded, lamps, bundle: 0, look, width, head, height: head + guests.length * ROWS.guest + (nested.length && (folded || open.has(station.id)) ? ROWS.fold : 0) };
	});
	const bundled = new Map<string, string>();
	for (const [host, members] of crowds(all, links, home)) {
		const card = all.find((c) => c.station.id === host)!;
		card.bundle = members.length;
		card.height += ROWS.fold;
		if (!open.has(bundleKey(host))) for (const id of members) bundled.set(id, host);
	}
	for (const [id, host] of bundled) home.set(id, host);
	const cards = all.filter((c) => !bundled.has(c.station.id));
	const kept = links.filter((l) => {
		const [a, b] = [home.get(l.a.entryId), home.get(l.b.entryId)];
		return a && b && a !== b;
	});
	const ports = new Map<string, number>();
	for (const l of kept) {
		const text = portsOf(l);
		for (const [id, port] of [[l.a.entryId, text.a], [l.b.entryId, text.b]] as const) ports.set(home.get(id)!, (ports.get(home.get(id)!) ?? 0) + jackWidth(port) + 6);
	}
	for (const c of cards) if (c.look === 'switch') c.width = Math.min(SWITCH_MAX, Math.max(c.width, Math.ceil(ports.get(c.station.id) ?? 0) + 30));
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
	const count = new Map<string, number>();
	for (const l of links) {
		const [a, b] = [home.get(l.a.entryId)!, home.get(l.b.entryId)!];
		for (const key of [`${a} ${b}`, `${b} ${a}`]) count.set(key, (count.get(key) ?? 0) + 1);
	}
	/** Kabel zum übergeordneten Gerät. */
	const cablesOf = (id: string) => count.get(`${id} ${parentOf.get(id)}`) ?? 0;
	const total = (ids: readonly string[]) => ids.reduce((sum, id) => sum + cablesOf(id), 0);
	const inner = (id: string) => role(id) < 3 || children.has(id) || byId.get(id)!.look !== 'end';
	const sizes = new Map<string, { width: number; height: number }>();
	/** Ein Teil einer Zeile: ein Gerät samt Teilbaum oder ein Stapel Endgeräte in Spalten. */
	interface Part { ids: string[]; stack: string[][]; lanes: number; width: number; height: number }
	const stackOf = (ids: string[]): Part => {
		const columns = Math.min(8, Math.max(1, Math.ceil(Math.sqrt(ids.length / 1.6))));
		const stack = Array.from({ length: columns }, (_, c) => ids.filter((_, i) => i % columns === c));
		const lanes = Math.max(...stack.map(total));
		return {
			ids, stack, lanes, width: columns * (lanes * LANE + TAG + SIZE.end.width) + (columns - 1) * ROW,
			height: Math.max(...stack.map((column) => column.reduce((sum, id) => sum + byId.get(id)!.height + ROW, -ROW)))
		};
	};
	interface Row { parts: Part[]; width: number; height: number; drop: number }
	const layouts = new Map<string, { rows: Row[]; channel: number; gap: number }>();
	// Von unten nach oben messen, ohne Rekursion: Eine lange Kette von Switches darf den Stapel nicht sprengen.
	const order: string[] = [...roots];
	for (let i = 0; i < order.length; i++) order.push(...(children.get(order[i]!) ?? []));
	const spanOf = (parts: Part[]) => parts.reduce((sum, p) => sum + p.width + GAP, -GAP);
	for (const id of order.toReversed()) {
		const own = children.get(id) ?? [];
		const leaves = own.filter((c) => !inner(c));
		const stacked = leaves.length > STACK;
		const parts: Part[] = own.filter((c) => inner(c) || !stacked).map((c) => ({ ids: [c], stack: [], lanes: 0, ...sizes.get(c)! }));
		if (stacked) parts.push(stackOf(leaves));
		const gap = spacing(total(own));
		const area = parts.reduce((sum, p) => sum + (p.width + GAP) * (p.height + TOP + TAIL), 0);
		const limit = spanOf(parts) <= WIDE ? Infinity : Math.max(WIDE, Math.sqrt(area * 1.8), ...parts.map((p) => p.width));
		const lines: Part[][] = [];
		for (const part of parts) {
			const row = lines.at(-1);
			if (row && spanOf([...row, part]) <= limit) row.push(part);
			else lines.push([part]);
		}
		const cables = (row: Part[]) => total(row.flatMap((p) => p.ids));
		const channel = lines.length > 1 ? GAP + total(own) * gap : 0;
		const rows = lines.map((row, i): Row => ({ parts: row, width: spanOf(row), height: Math.max(...row.map((p) => p.height)), drop: TOP + (i ? cables(row) : total(own)) * gap + TAIL }));
		layouts.set(id, { rows, channel, gap });
		sizes.set(id, {
			width: Math.max(byId.get(id)!.width, channel + Math.max(0, ...rows.map((r) => r.width))),
			height: byId.get(id)!.height + rows.reduce((sum, r) => sum + r.drop + r.height, 0)
		});
	}
	const corner = new Map<string, Point>();
	// Gruppen ohne Verbindung zueinander füllen Zeilen, sonst würde der Plan ein schmales Band.
	const area = roots.reduce((sum, id) => sum + sizes.get(id)!.width * sizes.get(id)!.height, 0);
	const widest = Math.max(4 * (SIZE.router.width + GAP), Math.sqrt(area * 1.8), ...roots.map((id) => sizes.get(id)!.width));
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
		const at = corner.get(id);
		if (!at) continue; // gestapelte Endgeräte haben ihren Platz schon
		const { width } = sizes.get(id)!;
		auto.set(id, { x: at.x + (width - byId.get(id)!.width) / 2, y: at.y });
		const { rows, channel, gap } = layouts.get(id)!;
		let top = at.y + byId.get(id)!.height;
		let passed = 0;
		rows.forEach((row, r) => {
			let bus = top + TOP / 2;
			top += row.drop;
			let x = at.x + channel + (width - channel - row.width) / 2;
			const link = (child: string, side?: number) => {
				const via = r ? { x: at.x + channel - GAP / 2 - passed * gap, y: bus } : undefined;
				parent.set(child, { id, ...(via && { via }), ...(side !== undefined && { side }) });
				if (!r) return;
				passed += cablesOf(child);
				bus += cablesOf(child) * gap;
			};
			for (const part of row.parts) {
				if (!part.stack.length) {
					corner.set(part.ids[0]!, { x, y: top });
					link(part.ids[0]!);
				}
				part.stack.forEach((column, c) => {
					const left = x + c * (part.lanes * LANE + TAG + SIZE.end.width + ROW);
					let y = top;
					// Die unterste Leitung läuft am weitesten links, so kreuzt keine den Abzweig einer anderen.
					let below = total(column);
					for (const leaf of column) {
						auto.set(leaf, { x: left + part.lanes * LANE + TAG, y });
						link(leaf, left + (below - 1) * LANE);
						y += byId.get(leaf)!.height + ROW;
						below -= cablesOf(leaf);
					}
				});
				x += part.width + GAP;
			}
			top += row.height;
		});
	}
	// Netzwerkgeräte ohne Kabel stehen darunter, damit man sieht, was noch fehlt.
	const lonely = cards.filter((c) => !auto.has(c.station.id)).toSorted((a, b) => rank(a.station) - rank(b.station) || a.station.title.localeCompare(b.station.title));
	const bottom = Math.max(0, ...[...auto].map(([id, p]) => p.y + byId.get(id)!.height + 3 * GAP));
	let [x, y, tall] = [0, bottom, 0];
	for (const c of lonely) {
		if (x && x + c.width > widest) {
			y += tall + 2 * GAP;
			x = tall = 0;
		}
		auto.set(c.station.id, { x, y });
		x += c.width + GAP;
		tall = Math.max(tall, c.height);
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
	const size = new Map(plan.cards.map((c) => [c.station.id, { w: c.width, h: c.height }]));
	// Übergeordnete stehen in auto immer vor ihren Kindern.
	const broods = Map.groupBy([...plan.auto.keys()].filter((id) => !out.has(id)), (id) => plan.parent.get(id)?.id ?? '');
	for (const [parent, ids] of broods) {
		const [from, to] = [plan.auto.get(parent), out.get(parent)];
		const at = ids.map((id) => {
			const p = plan.auto.get(id)!;
			return { id, x: p.x + (from && to ? to.x - from.x : 0), y: p.y + (from && to ? to.y - from.y : 0), ...size.get(id)! };
		});
		const others = [...out].map(([id, p]) => ({ ...p, ...size.get(id)! }));
		for (let down = Infinity; down; ) {
			down = 0;
			for (const a of at) for (const b of others) if (a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h) down = Math.max(down, b.y + b.h + ROW - a.y);
			for (const a of at) a.y += down;
		}
		for (const { id, x, y } of at) out.set(id, { x, y });
	}
	return out;
}

/** Ende einer Leitung an einer Karte. Ohne Text ist der Port unbekannt oder es fehlt der Platz. */
export interface Jack { x: number; y: number; text: string }
export interface Wire {
	link: TopologyLink;
	/** Ecken einer rechtwinkligen Leitung; leer bei einem Bogen. */
	points: Point[];
	/** Verlauf, um shift zur Seite versetzt. So laufen mehrere Streifen nebeneinander. */
	path: (shift: number) => string;
	jacks: Jack[];
	/** Platz des Schilds: seine Mitte, mit right sein rechtes Ende. */
	tag: Point & { right: boolean };
}

interface Run { link: TopologyLink; top: Card; low: Card; p: Point; q: Point; form: 'angle' | 'bow' | 'under'; via?: Point; side?: number; from: number; to: number; lane: number; jacks: [string, string] }

/** Leitungen mit ihren Buchsen. Buchsen stehen in der Reihenfolge ihrer Ziele, damit sich möglichst wenig kreuzt. */
export function wires(plan: Plan, positions: ReadonlyMap<string, Point>): Wire[] {
	const cards = new Map(plan.cards.map((c) => [c.station.id, c]));
	const twins = new Map<string, number>();
	const cables = new Map<string, number>();
	for (const l of plan.links) {
		const [a, b] = [plan.home.get(l.a.entryId)!, plan.home.get(l.b.entryId)!];
		const up = plan.parent.get(b)?.id === a ? a : plan.parent.get(a)?.id === b ? b : '';
		if (up) cables.set(up, (cables.get(up) ?? 0) + 1);
	}
	const runs = plan.links.map((link): Run => {
		const a = plan.home.get(link.a.entryId)!;
		const b = plan.home.get(link.b.entryId)!;
		const key = a < b ? `${a} ${b}` : `${b} ${a}`;
		const twin = twins.get(key) ?? 0;
		twins.set(key, twin + 1);
		const child = plan.parent.get(b)?.id === a ? b : plan.parent.get(a)?.id === b ? a : '';
		const first = child ? child === b : positions.get(a)!.y <= positions.get(b)!.y;
		const [top, low] = first ? [cards.get(a)!, cards.get(b)!] : [cards.get(b)!, cards.get(a)!];
		const [p, q] = [positions.get(top.station.id)!, positions.get(low.station.id)!];
		const ports = portsOf(link);
		const run: Run = { link, top, low, p, q, form: 'under', from: 0, to: 0, lane: 0, jacks: first ? [ports.a, ports.b] : [ports.b, ports.a] };
		const room = q.y - p.y - top.height;
		if (!child) return { ...run, form: room > 40 ? 'bow' : 'under' };
		// Kanal und Seitenweg gelten nur, solange beide Geräte noch so zueinander stehen, wie der Plan sie angeordnet hat.
		const [p0, q0] = [plan.auto.get(top.station.id)!, plan.auto.get(child)!];
		const by = { x: p.x - p0.x, y: p.y - p0.y };
		if (Math.abs(q.x - q0.x - by.x) > 1 || Math.abs(q.y - q0.y - by.y) > 1) return { ...run, form: room >= TOP + TAIL ? 'angle' : room > 40 ? 'bow' : 'under' };
		const { via, side } = plan.parent.get(child)!;
		const gap = spacing(cables.get(top.station.id) ?? 1);
		return {
			...run, form: 'angle',
			...(via && { via: { x: via.x + by.x - twin * gap, y: via.y + by.y + twin * gap } }),
			...(side !== undefined && { side: side + by.x - twin * LANE })
		};
	});

	const middle = (c: Card, at: Point) => at.x + c.width / 2;
	const edges = new Map<string, { run: Run; end: 0 | 1; aim: number; text: string }[]>();
	const attach = (edge: string, run: Run, end: 0 | 1, aim: number) => edges.set(edge, [...(edges.get(edge) ?? []), { run, end, aim, text: run.jacks[end] }]);
	for (const run of runs) {
		attach(`v ${run.top.station.id}`, run, 0, run.via?.x ?? run.side ?? middle(run.low, run.q));
		if (run.side === undefined) attach(`${run.form === 'under' ? 'v' : '^'} ${run.low.station.id}`, run, 1, middle(run.top, run.p));
	}
	for (const [edge, ends] of edges) {
		ends.sort((a, b) => a.aim - b.aim);
		const down = edge[0] === 'v';
		const { run, end } = ends[0]!;
		const [card, at] = end ? [run.low, run.q] : [run.top, run.p];
		const slots = ends.map((e) => Math.max(e.text ? jackWidth(e.text) : 12, down ? 0 : 50) + 6);
		const sum = slots.reduce((a, b) => a + b, 0);
		const squeeze = Math.min(1, (card.width - 24) / sum);
		let x = middle(card, at) - (sum * squeeze) / 2;
		ends.forEach((e, i) => {
			const centre = x + (slots[i]! * squeeze) / 2;
			x += slots[i]! * squeeze;
			if (e.end) e.run.to = centre;
			else e.run.from = centre;
			if (e.text && jackWidth(e.text) > slots[i]! * squeeze) e.run.jacks[e.end] = '';
		});
		if (!down) continue;
		const angled = ends.filter((e) => e.run.form === 'angle');
		angled.forEach(({ run: r, aim }, i) => (r.lane = aim < r.from ? i : angled.length - 1 - i));
		for (const { run: r } of angled) r.lane *= spacing(angled.length);
	}
	return runs.map(draw);
}

function draw(r: Run): Wire {
	const { link, p, q, top, low } = r;
	const bottom = p.y + top.height;
	const strip = top.look === 'switch' && top.height === top.head ? STRIP : 0;
	const upper = { x: r.from, y: bottom - strip, text: r.jacks[0] };
	if (r.form !== 'angle') {
		const under = r.form === 'under';
		const end = under ? q.y + low.height : q.y;
		const deep = Math.max(bottom, q.y + low.height) + 46;
		const bend = Math.max(30, (q.y - bottom) / 2);
		const [c1, c2] = under ? [deep, deep] : [bottom + bend, q.y - bend];
		return {
			link, points: [], path: (o) => `M${r.from + o} ${bottom}C${r.from + o} ${c1 + o} ${r.to + o} ${c2 + o} ${r.to + o} ${end}`,
			jacks: [upper, { x: r.to, y: under && low.look === 'switch' && low.height === low.head ? end - STRIP : end, text: r.jacks[1] }],
			tag: { x: (r.from + r.to) / 2, y: under ? (bottom + end) / 8 + deep * 0.75 : (bottom + q.y) / 2, right: false }
		};
	}
	const first = Math.max(bottom + 10, Math.min(bottom + TOP + r.lane, q.y - TAIL));
	const points: Point[] = [{ x: r.from, y: bottom }, { x: r.from, y: first }];
	let y = first;
	if (r.via) {
		points.push({ x: r.via.x, y: first }, r.via);
		y = r.via.y;
	}
	if (r.side !== undefined) {
		const stub = { x: q.x + DISC.x - DISC.r, y: q.y + DISC.y };
		points.push({ x: r.side, y }, { x: r.side, y: stub.y }, stub);
		return { link, points, path: (o) => track(points, o), jacks: [upper], tag: { x: stub.x - 7, y: stub.y, right: true } };
	}
	points.push({ x: r.to, y }, { x: r.to, y: q.y });
	return { link, points, path: (o) => track(points, o), jacks: [upper, { x: r.to, y: q.y, text: r.jacks[1] }], tag: { x: r.to, y: q.y - (r.jacks[1] ? 25 : 20), right: false } };
}

/** Linienzug aus waagerechten und senkrechten Stücken mit runden Ecken, seitlich um shift versetzt. */
function track(corners: readonly Point[], shift: number): string {
	const points = corners.filter((p, i) => !i || Math.abs(p.x - corners[i - 1]!.x) + Math.abs(p.y - corners[i - 1]!.y) > 0.5)
		.filter((p, i, all) => !i || i === all.length - 1 || (all[i - 1]!.x === p.x) !== (p.x === all[i + 1]!.x) || (all[i - 1]!.y === p.y) !== (p.y === all[i + 1]!.y));
	const way = (i: number) => {
		const [a, b] = [points[i], points[i + 1]];
		return a && b ? { x: Math.sign(b.x - a.x), y: Math.sign(b.y - a.y) } : { x: 0, y: 0 };
	};
	const moved = points.map((p, i) => {
		const [into, out] = [way(i - 1), way(i)];
		return { x: p.x - (into.y + out.y) * shift, y: p.y + (into.x + out.x) * shift };
	});
	return moved.reduce((path, p, i) => {
		const [last, next] = [moved[i - 1], moved[i + 1]];
		if (!last) return `M${p.x} ${p.y}`;
		if (!next) return `${path}L${p.x} ${p.y}`;
		const [into, out] = [way(i - 1), way(i)];
		const r = Math.min(9, Math.hypot(p.x - last.x, p.y - last.y) / 2, Math.hypot(next.x - p.x, next.y - p.y) / 2);
		return `${path}L${p.x - into.x * r} ${p.y - into.y * r}Q${p.x} ${p.y} ${p.x + out.x * r} ${p.y + out.y * r}`;
	}, '');
}

export interface Box { x: number; y: number; width: number; height: number }
export function bounds(plan: Plan, positions: ReadonlyMap<string, Point>, margin = 40): Box {
	if (!plan.cards.length) return { x: 0, y: 0, width: 400, height: 300 };
	const at = plan.cards.map((c) => ({ ...positions.get(c.station.id)!, width: c.width, height: c.height }));
	const x = Math.min(...at.map((p) => p.x)) - margin;
	const y = Math.min(...at.map((p) => p.y)) - margin;
	return { x, y, width: Math.max(...at.map((p) => p.x + p.width)) + margin - x, height: Math.max(...at.map((p) => p.y + p.height)) + margin - y };
}

/** Kürzt für eine Zeile der Karte. SVG kennt keinen eigenen Umbruch. */
export const clip = (text: string, limit: number) => (text.length > limit ? `${text.slice(0, limit - 1).trimEnd()}…` : text);
