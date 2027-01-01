import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TreeNode } from './api/client.ts';
import { editableSize, formatDate, formatRelative, formatSize } from './format.ts';
import { ancestors, childrenByParent, descendantCount, folderOptions, visibleRows } from './tree.ts';

const node = (id: string, parentId = '', kind: 'folder' | 'entry' = 'folder', canEdit = true) =>
	({ id, parentId, kind, canEdit, title: id }) as TreeNode;
const nodes = [node('a'), node('b', 'a'), node('c', 'b', 'entry'), node('d'), node('locked', 'd', 'folder', false), node('e', 'locked')];
const children = childrenByParent(nodes);

test('nur geöffnete Ordner zeigen Kinder', () => {
	const ids = (open: string[]) => visibleRows(children, new Set(open)).map((r) => `${r.level}${r.node.id}`);
	assert.deepEqual(ids([]), ['1a', '1d']);
	assert.deepEqual(ids(['b']), ['1a', '1d']);
	assert.deepEqual(ids(['a', 'b']), ['1a', '2b', '3c', '1d']);
});

test('Vorfahren und Nachfahren', () => {
	const byId = new Map(nodes.map((n) => [n.id, n]));
	assert.deepEqual(ancestors(byId, 'c').map((n) => n.id), ['a', 'b']);
	assert.deepEqual(ancestors(byId, 'fehlt'), []);
	assert.equal(descendantCount(children, 'a'), 2);
});

test('Zielordner ohne den eigenen Teilbaum und ohne gesperrte Ordner', () => {
	assert.deepEqual(folderOptions(children, 'a').map((o) => o.id), ['d', 'e']);
	assert.deepEqual(folderOptions(children).map((o) => o.id), ['a', 'b', 'd', 'e']);
});

test('Größen', () => {
	assert.equal(formatSize(128e9, 'en'), '128 GB');
	assert.equal(formatSize(64 * 1024 ** 3, 'en'), '64 GiB');
	assert.equal(formatSize(1.5e12, 'de'), '1,5 TB');
	assert.equal(formatSize(0, 'en'), '0 B');
	assert.equal(editableSize('128000000000'), '128 GB');
	assert.equal(editableSize(String(64 * 1024 ** 3)), '64 GiB');
	assert.equal(editableSize('1500'), '1500');
});

test('Zeitangaben', () => {
	const now = Date.parse('2026-06-10T12:00:00Z');
	assert.equal(formatRelative('2026-06-10T11:58:00Z', 'en', now), '2 minutes ago');
	assert.equal(formatRelative('2026-06-10T12:05:00Z', 'en', now), 'this minute');
	assert.equal(formatRelative('2026-06-09T11:00:00Z', 'en', now), 'yesterday');
	assert.equal(formatDate('2026-01-01', 'en'), 'Jan 1, 2026');
});
