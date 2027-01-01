import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Finding } from './api/client.ts';
import { best, wordsOf } from './palette.ts';
import { replaceSecret } from './secrets.ts';
import { combo } from './shortcuts.ts';

const at = (body: string, value: string, rule: Finding['rule'] = 'password'): Finding => {
	const lines = body.split('\n');
	const line = lines.findIndex((l) => l.includes(value));
	const start = lines[line]!.indexOf(value);
	return { fingerprint: 'x', rule, line: line + 1, start, end: start + value.length };
};

test('Zugangsdaten durch Verweis ersetzen', () => {
	const run = (body: string, rule?: Finding['rule'], url = 'https://vault.lan') => replaceSecret(body, at(body, 'Xk93', rule), 'Tresor', url);
	assert.equal(run('a\nPasswort: Xk93 \nb'), 'a\nPasswort: [Tresor](https://vault.lan) \nb');
	assert.equal(run('Passwort: Xk93', 'password', ''), 'Passwort: (Tresor)');
	assert.equal(run('Passwort: `Xk93`'), 'Passwort: [Tresor](https://vault.lan)');
	assert.equal(run('```yaml\nPASS: "Xk93"\n```'), '```yaml\nPASS: "<Tresor>"\n```');
	assert.equal(run('```\nx\n```\nPasswort: Xk93'), '```\nx\n```\nPasswort: [Tresor](https://vault.lan)');
	assert.equal(run('ftp://mo:Xk93@nas', 'url_password'), 'ftp://mo:***@nas');
	assert.equal(run('-----Xk93', 'private_key'), '-----Xk93');
});

test('Palette findet Wortanfänge vor Wortmitten und ignoriert Akzente', () => {
	const list = ['backup-server', 'Server', 'Überwachung', 'Observer'];
	const find = (q: string) => best(list, (t) => t, wordsOf(q), 3);
	assert.deepEqual(find('server'), ['Server', 'backup-server', 'Observer']);
	assert.deepEqual(find('uberw'), ['Überwachung']);
	assert.deepEqual(find('server back'), ['backup-server']);
	assert.deepEqual(find('nichts'), []);
});

test('Tastenfolgen', () => {
	const key = (k: string, more = {}) => ({ key: k, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...more }) as KeyboardEvent;
	assert.equal(combo(key('k', { ctrlKey: true }), false), 'mod+k');
	assert.equal(combo(key('k', { metaKey: true }), true), 'mod+k');
	assert.equal(combo(key('k', { ctrlKey: true }), true), ''); // auf dem Mac löscht das bis zum Zeilenende
	assert.equal(combo(key('?', { shiftKey: true }), false), '?');
	assert.equal(combo(key('N', { shiftKey: true }), false), 'N');
	assert.equal(combo(key('n', { altKey: true }), false), '');
});
