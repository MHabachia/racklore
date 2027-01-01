import assert from 'node:assert/strict';
import { test } from 'node:test';
import { links, plain, releasePage } from './about.ts';

test('veröffentlichte Version führt zu ihren eigenen Seiten', () => {
	const l = links('v0.1.0-beta.11');
	assert.equal(l.changes, 'https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.11');
	assert.equal(l.handbook, 'https://github.com/MHabachia/racklore/blob/v0.1.0-beta.11/docs/handbuch.md');
	assert.equal(plain('v0.1.0-beta.11'), '0.1.0-beta.11');
});

test('selbst gebaute Stände führen zur Liste und zum aktuellen Handbuch', () => {
	for (const version of ['dev', '', 'v1', 'v1.0.0/../x']) {
		assert.equal(releasePage(version), 'https://github.com/MHabachia/racklore/releases');
		assert.match(links(version).handbook, /\/blob\/main\//);
		assert.equal(plain(version), version);
	}
});
