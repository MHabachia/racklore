import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { EntryType } from './api/client.ts';
import { describeFound, matches } from './finds.ts';

const find = { title: 'Switch Keller', ips: ['10.0.0.2'], macs: ['9c:05:d6:00:00:02'], detail: 'USW 24', vendor: 'Ubiquiti', on: '' };

test('Funde filtern', () => {
	for (const q of ['', ' keller ', 'KELLER usw', '10.0.0', '9C:05', 'ubiq']) assert.ok(matches(find, q), q);
	assert.ok(!matches(find, 'keller dach'));
});

test('Abweichungen beschreiben', () => {
	const type = { id: 'vm', builtin: false, fields: [{ key: 'ram', label: 'Speicher', kind: 'size' }] } as unknown as EntryType;
	assert.deepEqual(describeFound(type, 'ram', '8589934592', 'de'), { label: 'Speicher', value: '8 GiB' });
	assert.match(describeFound(type, 'nic:aa:bb', '10.0.0.1', 'de').label, /aa:bb/);
	assert.deepEqual(describeFound(undefined, 'weg', 'x', 'de'), { label: 'weg', value: 'x' });
});
