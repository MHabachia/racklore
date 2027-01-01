import assert from 'node:assert/strict';
import { test } from 'node:test';
import { findTrigger, rank } from './suggest.ts';

test('Auslöser vor dem Cursor', () => {
	assert.deepEqual(findTrigger('/tab'), { kind: 'slash', query: 'tab', length: 4 });
	assert.deepEqual(findTrigger('siehe /'), { kind: 'slash', query: '', length: 1 });
	assert.deepEqual(findTrigger('auf [[pve 0'), { kind: 'link', query: 'pve 0', length: 7 });
	for (const text of ['/etc/nginx', 'und/oder', '[[fertig]]', 'http://nas', '']) assert.equal(findTrigger(text), null, text);
});

test('Reihenfolge der Vorschläge', () => {
	assert.deepEqual(rank(['Netzwerk', 'Mein Netz', 'Subnetz', 'Host'], 'netz', (s) => s), ['Netzwerk', 'Mein Netz', 'Subnetz']);
	assert.deepEqual(rank(['Übersicht'], 'uber', (s) => s), ['Übersicht']);
	assert.equal(rank(['a', 'b', 'c'], '', (s) => s, 2).length, 2);
});
