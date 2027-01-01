import assert from 'node:assert/strict';
import { test } from 'node:test';
import { diffLines, hunks } from './diff.ts';

const show = (a: string, b: string) => diffLines(a, b).map((l) => l.op + l.text).join('|');

test('Zeilenvergleich', () => {
	assert.equal(show('a\nb\nc', 'a\nx\nc'), ' a|-b|+x| c');
	assert.equal(show('a\nb', 'a\nb'), ' a| b');
	assert.equal(show('', 'neu'), '+neu');
	assert.equal(show('weg', ''), '-weg');
	assert.equal(show('a\nb\nc\nd', 'b\nd\ne'), '-a| b|-c| d|+e');
});

test('beide Seiten lassen sich aus dem Vergleich wiederherstellen', () => {
	let seed = 7;
	const random = (n: number) => (seed = (seed * 1103515245 + 12345) % 2147483648) % n;
	for (let i = 0; i < 300; i++) {
		const text = () => Array.from({ length: random(25) }, () => 'abcde'[random(5)]).join('\n');
		const [a, b] = [text(), text()];
		const d = diffLines(a, b, i % 3 ? undefined : 4);
		assert.equal(d.filter((l) => l.op !== '+').map((l) => l.text).join('\n'), a);
		assert.equal(d.filter((l) => l.op !== '-').map((l) => l.text).join('\n'), b);
	}
});

test('unveränderte Strecken werden zusammengefasst', () => {
	const lines = Array.from({ length: 30 }, (_, i) => String(i));
	const changed = lines.with(15, 'x');
	assert.deepEqual(hunks(diffLines(lines.join('\n'), changed.join('\n'))).map((h) => [h.skipped, h.lines.length]), [[12, 8], [11, 0]]);
	assert.deepEqual(hunks(diffLines('a', 'a')), []);
});
