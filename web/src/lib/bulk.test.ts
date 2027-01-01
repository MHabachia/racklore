import assert from 'node:assert/strict';
import { test } from 'node:test';
import { runEach } from './bulk.ts';

test('macht nach einem Fehler weiter und nennt die Betroffenen in Reihenfolge', async () => {
	const seen: number[] = [];
	const progress: number[] = [];
	const failed = await runEach([1, 2, 3, 4, 5], async (n) => {
		await new Promise((r) => setTimeout(r, 6 - n));
		seen.push(n);
		if (n % 2 === 0) throw new Error(`nein ${n}`);
	}, (done) => progress.push(done));
	assert.deepEqual(seen.sort(), [1, 2, 3, 4, 5]);
	assert.deepEqual(progress, [1, 2, 3, 4, 5]);
	assert.deepEqual(failed.map((f) => [f.item, (f.error as Error).message]), [[2, 'nein 2'], [4, 'nein 4']]);
});

test('hält die Höchstzahl gleichzeitiger Anfragen ein', async () => {
	let running = 0, most = 0;
	const work = async () => {
		most = Math.max(most, ++running);
		await new Promise((r) => setTimeout(r, 1));
		running--;
	};
	assert.deepEqual(await runEach(Array.from({ length: 20 }), work, undefined, 3), []);
	assert.equal(most, 3);
	most = 0;
	await runEach([1, 2, 3], work, undefined, 1);
	assert.equal(most, 1);
	assert.deepEqual(await runEach([], work), []);
});
