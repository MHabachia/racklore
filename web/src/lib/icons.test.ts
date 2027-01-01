import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { deviceIcons, pickIcon, placeIcons, typeIcons, uiIcons } from './icons.ts';

test('eigenes Symbol vor Geräteart vor Typ', () => {
	assert.equal(pickIcon('cloud', 'router', 'device'), 'cloud');
	assert.equal(pickIcon('', 'access_point', 'device'), 'accesspoint');
	assert.equal(pickIcon('', '', 'device'), 'device');
	assert.equal(pickIcon(), 'note');
});

test('unbekannte Namen gelten als nicht gesetzt', () => {
	assert.equal(pickIcon('gibtsnicht', 'router', 'device'), 'router');
	assert.equal(pickIcon('constructor', '', 'vm'), 'vm');
	assert.equal(pickIcon('', 'toaster', 'device'), 'device');
});

test('jede Geräteart des Servers hat Symbol und Namen', () => {
	const source = readFileSync(new URL('../../../internal/entrytype/builtin.go', import.meta.url), 'utf8');
	const kinds = [...source.match(/var deviceTypes = \[\]string\{([^}]+)\}/)![1]!.matchAll(/"([^"]+)"/g)].map((x) => x[1]!);
	assert.deepEqual(kinds.toSorted(), Object.keys(deviceIcons).toSorted());
	for (const lang of ['de', 'en']) {
		const texts = JSON.parse(readFileSync(new URL(`../../messages/${lang}.json`, import.meta.url), 'utf8')) as Record<string, string>;
		for (const k of kinds) assert.ok(texts[`option_${k}`], `${lang}: ${k}`);
		for (const name of Object.keys(typeIcons)) assert.ok(texts[`icon_${name}`] ?? texts[`type_${name}`], `${lang}: ${name}`);
	}
	for (const name of Object.values(deviceIcons)) assert.ok(typeIcons[name], name);
});

test('kein Symbolname wird von der Bedienung verdeckt', () => {
	for (const name of Object.keys(typeIcons)) assert.ok(!(name in uiIcons) && !(name in placeIcons) && /^[a-z][a-z-]{0,31}$/.test(name), name);
});
