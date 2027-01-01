import assert from 'node:assert/strict';
import { test } from 'node:test';
import { demote, mdTable, plain } from './markdown.ts';

test('Text bleibt eine Zeile und wird nicht als Auszeichnung gelesen', () => {
	assert.equal(plain(' a|b\n*c* <img> [x](y) '), 'a\\|b \\*c\\* \\<img\\> \\[x\\](y)');
	assert.equal(mdTable(['A', 'B'], [['1|2', '']]), '| A | B |\n| --- | --- |\n| 1\\|2 |  |');
});

test('Überschriften rücken ein, Code nicht', () => {
	const text = '# Eins\n\n###### Sechs\n#kein Titel\n```sh\n# Kommentar\n~~~\n```\n## Zwei\n~~~~\n~~~\n# noch Code\n~~~~\n#';
	assert.equal(demote(text, 3), '#### Eins\n\n###### Sechs\n#kein Titel\n```sh\n# Kommentar\n~~~\n```\n##### Zwei\n~~~~\n~~~\n# noch Code\n~~~~\n####');
});
