import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TreeNode } from './api/client.ts';
import { carriers } from './carriers.ts';

const node = (id: string, status = 'active') => ({ id, status, title: id }) as TreeNode;
const on = (sourceId: string, targetId: string) => ({ type: 'runs_on' as const, sourceId, targetId });
const down = (n: TreeNode) => n.status === 'offline';
const shape = (list: ReturnType<typeof carriers>) => list.map((c) => [c.node.id, c.guests.map((g) => [g.node.id, g.inner.map((n) => n.id)])]);

test('ordnet Gäste über mehrere Stufen ihrem Host zu', () => {
	const nodes = ['h', 'vm', 'c1', 'c2', 'frei'].map((id) => node(id));
	assert.deepEqual(shape(carriers(nodes, [on('vm', 'h'), on('c1', 'vm'), on('c2', 'vm')], down)), [['h', [['vm', ['c1', 'c2']]]]]);
});

test('stellt Ausfälle nach vorn', () => {
	const nodes = [node('a'), node('b'), node('x'), node('y'), node('z', 'offline')];
	const list = carriers(nodes, [on('x', 'a'), on('y', 'b'), on('z', 'b')], down);
	assert.deepEqual(shape(list), [['b', [['z', []], ['y', []]]], ['a', [['x', []]]]]);
	assert.deepEqual(list.map((c) => c.troubled), [true, false]);
});

test('übersteht Kreise, fremde Arten und verborgene Einträge', () => {
	const nodes = ['a', 'b', 'h', 'g'].map((id) => node(id));
	const relations = [on('a', 'b'), on('b', 'a'), on('g', 'h'), on('h', 'verborgen'), { ...on('a', 'h'), type: 'depends_on' as const }];
	assert.deepEqual(shape(carriers(nodes, relations, down)), [['h', [['g', []]]]]);
	assert.deepEqual(shape(carriers(nodes, [on('g', 'h'), on('a', 'g'), on('b', 'a'), on('a', 'b')], down)), [['h', [['g', ['a', 'b']]]]]);
});
