import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Station, TopologyLink } from '../api/client.ts';
import { formatSpeed, formatVlans, parseVlans, seenFrom } from '../cable.ts';
import { bounds, buildPlan, CARD, clip, place, wires, type Plan } from './plan.ts';

const s = (id: string, role: Station['role'] = '', hosts: string[] = []) => ({ id, title: id, slug: id, typeId: 'host', status: '', deviceType: '', icon: '', canEdit: true, role, hosts, hops: -1, vlans: [], hidden: false }) as Station;
const l = (a: string, b: string, relation = false) => ({ id: `${a}-${b}-${relation}`, a: { entryId: a, port: '' }, b: { entryId: b, port: '' }, relation, untagged: 0, tagged: [], medium: '', speed: 0, label: '', note: '', canEdit: true }) as TopologyLink;
const none = new Set<string>();

function overlaps(plan: Plan) {
	const at = plan.cards.map((c) => ({ id: c.station.id, h: c.height, ...plan.auto.get(c.station.id)! })).sort((a, b) => a.x - b.x);
	const hits: string[] = [];
	at.forEach((a, i) => {
		for (let k = i + 1; k < at.length && at[k]!.x < a.x + CARD.width; k++) {
			const b = at[k]!;
			if (a.y < b.y + b.h && b.y < a.y + a.h) hits.push(`${a.id}/${b.id}`);
		}
	});
	return hits;
}

const stations = [s('pc'), s('pve'), s('sw', 'switch'), s('fw', 'router'), s('net', 'internet'), s('vm', '', ['pve']), s('app', '', ['vm']), s('ap', 'switch')];
const links = [l('net', 'fw'), l('fw', 'sw'), l('sw', 'pve'), l('sw', 'pc'), l('ap', 'sw', true)];

test('Netzplan: vom Internet abwärts, Gäste in ihrem Host', () => {
	const plan = buildPlan(stations, links, none);
	const y = (id: string) => plan.auto.get(id)!.y;
	assert.ok(y('net') < y('fw') && y('fw') < y('sw') && y('sw') < y('pve') && y('sw') < y('ap'));
	assert.equal(plan.home.get('app'), 'pve');
	assert.equal(plan.cards.length, 6);
	assert.deepEqual([plan.cards.find((c) => c.station.id === 'pve')!.folded, plan.cards.find((c) => c.station.id === 'pve')!.guests.length], [2, 0]);
	const open = buildPlan(stations, links, new Set(['pve'])).cards.find((c) => c.station.id === 'pve')!;
	assert.deepEqual(open.guests.map((g) => [g.station.id, g.depth]), [['vm', 0], ['app', 1]]);
	assert.ok(open.height > CARD.height);
	assert.deepEqual(overlaps(plan), []);
});

test('Netzplan: Router in einer VM bleibt sichtbar, Kabel enden an ihrem Host', () => {
	const plan = buildPlan([s('net', 'internet'), s('pve'), s('opn', 'router', ['pve']), s('sw', 'switch')], [l('net', 'opn'), l('pve', 'sw')], none);
	assert.deepEqual(plan.cards.find((c) => c.station.id === 'pve')!.guests.map((g) => g.station.id), ['opn']);
	assert.equal(plan.parent.get('pve')?.id, 'net');
	assert.equal(plan.parent.get('sw')?.id, 'pve');
	assert.equal(wires(plan, plan.auto).length, 2);
});

test('Netzplan: ohne Internet, mit Ringen und Einzelgeräten bleibt nichts liegen', () => {
	const ring = [s('a', 'switch'), s('b', 'switch'), s('c', 'switch'), s('x', '', ['y']), s('y', '', ['x']), s('allein', 'switch')];
	const plan = buildPlan(ring, [l('a', 'b'), l('b', 'c'), l('c', 'a'), l('a', 'b'), l('a', 'a')], none);
	assert.ok(plan.cards.every((c) => plan.auto.has(c.station.id)));
	assert.deepEqual(overlaps(plan), []);
	const paths = wires(plan, plan.auto);
	assert.equal(paths.length, 4, 'ein Kabel zu sich selbst fehlt');
	assert.equal(new Set(paths.map((w) => w.path)).size, 4, 'jede Leitung ist einzeln zu sehen');
	assert.ok(paths.every((w) => !/NaN|undefined/.test(w.path)));
	const empty = buildPlan([], [], none);
	assert.ok(bounds(empty, empty.auto).width > 0);
});

test('Netzplan: gespeicherte Plätze gehen vor', () => {
	const plan = buildPlan(stations, links, none);
	const at = place(plan, new Map([['pc', { x: 999, y: -5 }], ['weg', { x: 0, y: 0 }]]));
	assert.deepEqual(at.get('pc'), { x: 999, y: -5 });
	assert.ok(!at.has('weg') && at.size === plan.cards.length);
	assert.ok(wires(plan, at).every((w) => !w.path.includes('NaN')));
});

test('Netzplan: 1.000 Geräte überlappen nicht und stehen schnell', () => {
	const many = [s('net', 'internet'), s('fw', 'router')];
	const cables = [l('net', 'fw')];
	for (let i = 0; i < 40; i++) {
		many.push(s(`sw${i}`, 'switch'));
		cables.push(l(i < 4 ? 'fw' : `sw${i % 4}`, `sw${i}`), l(`sw${i}`, `sw${(i + 7) % 40}`));
	}
	for (let i = 0; i < 960; i++) {
		many.push(s(`h${i}`));
		cables.push(l(`sw${i % 40}`, `h${i}`));
		if (i % 2) cables.push(l(`sw${(i + 1) % 40}`, `h${i}`));
	}
	const from = performance.now();
	const plan = buildPlan(many, cables, none);
	const drawn = wires(plan, plan.auto);
	const ms = performance.now() - from;
	console.log(`Netzplan mit ${many.length} Geräten und ${cables.length} Kabeln: ${Math.round(ms)} ms`);
	assert.equal(drawn.length, cables.length);
	assert.deepEqual(overlaps(plan), []);
	assert.ok(ms < 1000);
	const { width, height } = bounds(plan, plan.auto);
	assert.ok(width / height < 3 && height / width < 3, `Seitenverhältnis ${Math.round(width)} × ${Math.round(height)}`);

	// Leitungen zu untergeordneten Geräten laufen an fremden Karten vorbei.
	const at = plan.cards.map((c) => ({ id: c.station.id, x: plan.auto.get(c.station.id)!.x, y: plan.auto.get(c.station.id)!.y, h: c.height }));
	const crossed = new Set<string>();
	for (const w of drawn) {
		const [a, b] = [w.link.a.entryId, w.link.b.entryId];
		if ((plan.parent.get(b)?.id !== a && plan.parent.get(a)?.id !== b) || w.path.includes('C')) continue;
		let [x, y] = [0, 0];
		for (const [, op, one, two] of w.path.matchAll(/([MVH])([-\d.]+)(?: ([-\d.]+))?/g)) {
			const next = op === 'M' ? [Number(one), Number(two)] : op === 'H' ? [Number(one), y] : [x, Number(one)];
			if (op !== 'M')
				for (const c of at)
					if (c.id !== a && c.id !== b && Math.max(x, next[0]!) > c.x && Math.min(x, next[0]!) < c.x + CARD.width && Math.max(y, next[1]!) > c.y && Math.min(y, next[1]!) < c.y + c.h) crossed.add(`${w.link.id} durch ${c.id}`);
			[x, y] = next as [number, number];
		}
	}
	assert.deepEqual([...crossed], []);
});

test('Kabel: VLAN-Listen, Tempo und Blickrichtung', () => {
	assert.deepEqual(parseVlans('10, 30-32 20;10'), [10, 20, 30, 31, 32]);
	assert.deepEqual(parseVlans(''), []);
	for (const bad of ['0', '4095', 'a', '20-10', '1.5']) assert.equal(parseVlans(bad), null, bad);
	assert.equal(formatVlans([32, 10, 30, 31, 20, 21]), '10, 20, 21, 30–32');
	assert.deepEqual(parseVlans(formatVlans([1, 5, 6, 7])), [1, 5, 6, 7]);
	assert.equal(formatSpeed(2500, 'de'), '2,5 Gbit/s');
	assert.equal(formatSpeed(100, 'de'), '100 Mbit/s');
	assert.equal(seenFrom(l('a', 'b'), 'b').peer.entryId, 'a');
	assert.equal(clip('kurz', 10), 'kurz');
	assert.equal(clip('ein langer Name', 6), 'ein l…');
});
