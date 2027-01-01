import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Station, TopologyLink } from '../api/client.ts';
import { align, GRID, inside, snap, Steps } from './arrange.ts';
import { BUNDLE, buildPlan, bundleKey, place, wires, type Plan } from './plan.ts';

const s = (id: string, role: Station['role'] = '', hosts: string[] = []) => ({ id, title: id, slug: id, typeId: 'device', status: '', deviceType: '', icon: '', canEdit: true, role, hosts, hops: -1, vlans: [], hidden: false }) as Station;
const l = (a: string, b: string) => ({ id: `${a}-${b}`, a: { entryId: a, port: '' }, b: { entryId: b, port: '' }, relation: true, untagged: 0, tagged: [], medium: '', speed: 0, label: '', note: '', canEdit: true }) as TopologyLink;
const none = new Set<string>();
const overlapping = (plan: Plan, at: ReadonlyMap<string, { x: number; y: number }>) =>
	plan.cards.flatMap((a, i) => plan.cards.slice(i + 1).filter((b) => {
		const [p, q] = [at.get(a.station.id)!, at.get(b.station.id)!];
		return p.x < q.x + b.width && q.x < p.x + a.width && p.y < q.y + b.height && q.y < p.y + a.height;
	}).map((b) => `${a.station.id}/${b.station.id}`));

const hosts = (n: number) => Array.from({ length: n }, (_, i) => `h${i}`);
const home = (n: number) => ({
	stations: [s('box', 'router'), s('sw', 'switch'), s('srv'), s('vm', '', ['srv']), ...hosts(n).map((h) => s(h))],
	links: [l('box', 'sw'), l('sw', 'srv'), ...hosts(n).map((h) => l('box', h))]
});

test('Bündel: viele Endgeräte an einer Karte stehen erst nach dem Aufklappen einzeln da', () => {
	const few = home(BUNDLE - 1);
	assert.equal(buildPlan(few.stations, few.links, none).bundled.size, 0);
	const many = home(BUNDLE + 5);
	many.links.push(l('sw', 'h0')); // zwei Nachbarn: gehört in kein Bündel
	const plan = buildPlan(many.stations, many.links, none);
	assert.deepEqual(plan.cards.map((c) => c.station.id).sort(), ['box', 'h0', 'srv', 'sw']);
	assert.equal(plan.cards.find((c) => c.station.id === 'box')!.bundle, BUNDLE + 4);
	assert.equal(plan.home.get('h3'), 'box');
	assert.equal(wires(plan, plan.auto).length, 4);
	const open = buildPlan(many.stations, many.links, new Set([bundleKey('box')]));
	assert.equal(open.cards.length, BUNDLE + 8);
	assert.equal(open.cards.find((c) => c.station.id === 'box')!.bundle, BUNDLE + 4, 'lässt sich wieder einklappen');
	assert.deepEqual(overlapping(open, open.auto), []);
});

test('Anordnung: Neues steht beim verschobenen Gerät und verdeckt nichts', () => {
	const { stations, links } = home(BUNDLE + 5);
	const closed = buildPlan(stations, links, none);
	const saved = new Map([...closed.auto].map(([id, p]) => [id, { x: p.x + 3000, y: p.y + 500 }]));
	const open = buildPlan(stations, links, new Set([bundleKey('box')]));
	const at = place(open, saved);
	for (const [id, p] of saved) assert.deepEqual(at.get(id), p, `${id} bleibt stehen`);
	assert.deepEqual(overlapping(open, at), []);
	const box = at.get('box')!;
	assert.ok(hosts(5).every((h) => Math.abs(at.get(h)!.x - box.x) < 2000 && at.get(h)!.y > box.y));
});

test('Ausrichten und Verteilen: eine Linie, gleiche Abstände, nichts verdeckt', () => {
	const plan = buildPlan([s('a', 'switch'), s('b', 'switch'), s('c', 'switch')], [], none);
	const ids = new Set(['a', 'b', 'c']);
	const at = new Map([['a', { x: 0, y: 0 }], ['b', { x: 30, y: 10 }], ['c', { x: 700, y: 300 }]]);
	const row = align('row', plan, at, ids);
	assert.deepEqual([...row.values()].map((p) => p.y), [0, 0, 0]);
	assert.deepEqual(overlapping(plan, row), []);
	assert.deepEqual(row.get('c'), { x: 700, y: 0 });
	const column = align('column', plan, at, ids);
	assert.deepEqual([...column.values()].map((p) => p.x), [0, 0, 0]);
	assert.deepEqual(overlapping(plan, column), []);
	const spread = align('spread-x', plan, row, ids);
	assert.deepEqual([spread.get('a')!.x, spread.get('b')!.x, spread.get('c')!.x], [0, 350, 700]);
	assert.deepEqual(overlapping(plan, align('spread-y', plan, column, ids)), []);
	assert.equal(align('row', plan, at, new Set(['a'])).size, 0);
	assert.deepEqual(snap({ x: GRID * 3 + 1, y: -GRID - 1 }), { x: GRID * 3, y: -GRID });
	assert.deepEqual(inside(plan, at, { x: 100, y: 20, width: 620, height: 285 }), ['a', 'b', 'c']);
	assert.deepEqual(inside(plan, at, { x: 690, y: 290, width: 5, height: 5 }), []);
});

test('Rückgängig und Wiederholen: ein neuer Schritt verwirft das Zurückgenommene', () => {
	let steps = new Steps<number>().push(1).push(2);
	const back = steps.undo(3)!;
	assert.equal(back.value, 2);
	assert.equal(back.steps.redo(2)!.value, 3);
	steps = back.steps.push(2);
	assert.equal(steps.redo(9), null);
	assert.equal(new Steps<number>().undo(1), null);
});
