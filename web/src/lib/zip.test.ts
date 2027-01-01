import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { crc32, zip } from './zip.ts';

test('CRC-32 entspricht dem Prüfwert der Norm', () => {
	assert.equal(crc32(new TextEncoder().encode('123456789')), 0xcbf43926);
});

test('ein fremdes Programm liest das Archiv', async () => {
	const dir = mkdtempSync(join(tmpdir(), 'racklore-'));
	try {
		const blob = await zip([{ path: 'a/b.md', data: new Blob(['# Hallo']) }, { path: 'leer.md', data: new Blob([]) }]);
		writeFileSync(join(dir, 'x.zip'), new Uint8Array(await blob.arrayBuffer()));
		assert.match(execFileSync('unzip', ['-t', join(dir, 'x.zip')], { encoding: 'utf8' }), /No errors detected/);
		assert.equal(execFileSync('unzip', ['-p', join(dir, 'x.zip'), 'a/b.md'], { encoding: 'utf8' }), '# Hallo');
	} finally {
		rmSync(dir, { recursive: true });
	}
});
