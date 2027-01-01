import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { GraphData, GraphNode, Relation, RelationType } from './graph.ts';
import { applyFilter, relationTypes } from './graph.ts';
import { toSvg } from './export.ts';
import { layout, SPACING } from './layout.ts';

const distance = (p: Float64Array, a: number, b: number) => Math.hypot(p[2 * a]! - p[2 * b]!, p[2 * a + 1]! - p[2 * b + 1]!);

test('Anordnung: Verbundenes liegt näher als Fremdes, nichts liegt aufeinander', () => {
	const edges = [];
	for (let g = 0; g < 5; g++) for (let i = 1; i < 12; i++) edges.push(g * 12, g * 12 + i);
	const p = layout(60, new Int32Array(edges));
	assert.ok(p.every(Number.isFinite));
	let linked = 0;
	for (let e = 0; e < edges.length; e += 2) linked += distance(p, edges[e]!, edges[e + 1]!) / (edges.length / 2);
	let all = 0;
	let closest = Infinity;
	for (let a = 0; a < 60; a++)
		for (let b = a + 1; b < 60; b++) {
			all += distance(p, a, b) / 1770;
			closest = Math.min(closest, distance(p, a, b));
		}
	assert.ok(linked * 2 < all, `verbunden ${linked}, alle ${all}`);
	assert.ok(closest > SPACING * 0.2, `Mindestabstand ${closest}`);
	assert.deepEqual(layout(60, new Int32Array(edges)), p);
});

test('Anordnung: Bekanntes bleibt liegen, Neues kommt daneben', () => {
	const p = layout(3, new Int32Array([0, 2]), new Float64Array([1000, 50, -300, 0, NaN, NaN]), true);
	assert.deepEqual([...p.slice(0, 4)], [1000, 50, -300, 0]);
	assert.ok(distance(p, 0, 2) < 4 * SPACING);
	assert.equal(layout(0, new Int32Array()).length, 0);
	assert.equal(layout(1, new Int32Array()).length, 2);
});

test('Anordnung: 2.000 Einträge in vertretbarer Zeit', () => {
	const edges = [];
	for (let i = 1; i < 2000; i++) edges.push(i, Math.floor(i / 8));
	const from = performance.now();
	layout(2000, new Int32Array(edges));
	const ms = performance.now() - from;
	console.log(`Anordnung mit 2.000 Einträgen: ${Math.round(ms)} ms`);
	assert.ok(ms < 10_000);
});

const node = (id: string, typeId = 'host', tags: string[] = []) => ({ id, title: id, slug: id, typeId, status: '', tags, canEdit: true }) as GraphNode;
const data: GraphData = {
	nodes: [node('a', 'host', ['x']), node('b', 'vm', ['x']), node('<script>&"')],
	relations: [{ id: '1', sourceId: 'a', targetId: 'b', type: 'runs_on', note: '', canEdit: true }, { id: '2', sourceId: 'a', targetId: '<script>&"', type: 'connected_to', note: '', canEdit: true }] as Relation[],
	hidden: 0
};

test('Filter entfernen auch die Beziehungen ausgeblendeter Einträge', () => {
	const f = (typeId: string, tag: string, types: RelationType[] = [...relationTypes]) => {
		const r = applyFilter(data, { typeId, tag, types: new Set(types) });
		return [r.nodes.length, r.relations.length];
	};
	assert.deepEqual(f('', ''), [3, 2]);
	assert.deepEqual(f('', 'x'), [2, 1]);
	assert.deepEqual(f('host', ''), [2, 1]);
	assert.deepEqual(f('', '', ['depends_on']), [3, 0]);
});

test('SVG-Export maskiert Titel', () => {
	const palette = { background: '#fff', text: '#000', node: () => '#888', shape: () => 'circle' as const, icon: () => 'router', relation: Object.fromEntries(relationTypes.map((t) => [t, '#111'])) as Record<RelationType, string> };
	const legend = Object.fromEntries(relationTypes.map((t) => [t, t])) as Record<RelationType, string>;
	const { svg, width, height } = toSvg(data, new Map([['a', { x: 0, y: 0 }], ['b', { x: 100, y: 50 }]]), palette, legend);
	assert.ok(!svg.includes('<script>') && svg.includes('&#60;script&#62;&#38;&#34;'));
	assert.equal(svg.split('scale(').length - 1, 3, 'ein Symbol je Eintrag');
	assert.ok(width > 100 && height > 50 && !svg.includes('NaN'));
	assert.equal(svg.match(/<circle/g)?.length, 3);
	assert.equal(svg.match(/marker-end/g)?.length, 1);
});
