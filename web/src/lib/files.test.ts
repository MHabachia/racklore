import assert from 'node:assert/strict';
import { test } from 'node:test';
import { flattenFolders, folderPath } from './files.ts';

const folders = [
	{ id: 'a', parentId: '', title: 'A' },
	{ id: 'b', parentId: 'a', title: 'B' },
	{ id: 'c', parentId: '', title: 'C' },
	{ id: 'd', parentId: 'b', title: 'D' }
];

test('Ordner stehen unter ihrem Elternordner, der ausgenommene Zweig fehlt', () => {
	assert.deepEqual(flattenFolders(folders).map((f) => f.id + f.level), ['a0', 'b1', 'd2', 'c0']);
	assert.deepEqual(flattenFolders(folders, 'b').map((f) => f.id), ['a', 'c']);
});

test('Pfad beginnt außen und verträgt unbekannte Ordner', () => {
	assert.deepEqual(folderPath(folders, 'd').map((f) => f.id), ['a', 'b', 'd']);
	assert.deepEqual(folderPath(folders, 'weg'), []);
});
