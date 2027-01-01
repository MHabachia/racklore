import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { EntryType } from './api/client.ts';
import { availableColumns, shownColumns, toggleColumn } from './columns.ts';

const host = { id: 'host', fields: [{ key: 'nics', kind: 'interfaces' }, { key: 'ram', kind: 'size' }, { key: 'cpu', kind: 'text' }] } as unknown as EntryType;
const keys = (list: { key: string }[]) => list.map((c) => c.key).join(' ');
const items = [{ fields: { ram: '1' } }];

test('Ohne Auswahl bleiben leere Felder und der Ordner weg', () => {
	assert.equal(keys(shownColumns(host, { sort: 'title' }, items)), 'status interfaces ram tags updated');
	assert.equal(keys(shownColumns(host, { sort: 'cpu', columns: null }, items)), 'status interfaces ram cpu tags updated');
	assert.equal(keys(shownColumns(undefined, { sort: 'title' }, items)), 'type status interfaces ports tags updated');
});

test('Die Auswahl gilt auch für leere Felder und übergeht Unbekanntes', () => {
	assert.equal(keys(shownColumns(host, { sort: 'title', columns: ['title', 'weg', 'cpu', 'folder'] }, items)), 'folder cpu');
	assert.equal(keys(availableColumns(host)), 'type status folder interfaces ram cpu tags updated');
});

test('Alle Spalten abwählen ist etwas anderes als keine Auswahl', () => {
	const columns = toggleColumn([{ key: 'status' }], 'status');
	assert.deepEqual(columns, ['title']);
	assert.equal(keys(shownColumns(host, { sort: 'title', columns }, items)), '');
	assert.deepEqual(toggleColumn([{ key: 'status' }], 'cpu'), ['title', 'status', 'cpu']);
});
