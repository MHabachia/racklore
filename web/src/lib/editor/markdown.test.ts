import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isLossless, meaning, toDoc, toMarkdown } from './markdown.ts';

const id = '01a2b504-723f-7bf8-b9ef-17e574b907e1';
const kinds = (md: string) => (toDoc(md).content ?? []).map((n) => n.type);

/** Diese Bausteine muss der Editor wirklich bearbeiten können, ein Rohblock genügt nicht. */
const editable: Record<string, string> = {
	absatz: 'Text mit **fett**, *kursiv*, ~~weg~~, `code` und [Link](https://a.example/x?y=1&z=2).',
	umbruch: 'erste Zeile\nzweite Zeile  \nharter Umbruch',
	sonderzeichen: 'Pfad C:\\temp, 5 * 3 * 2, a_b_c, 1 < 2 & 3 > 2, `${VAR}` und \\*Stern\\*',
	ueberschriften: '# Eins\n\n## Zwei mit `code`\n\n###### Sechs',
	liste: '- a\n- b\n  - b1\n  - b2\n    - tief\n- c',
	nummern: '3. drei\n4. vier\n   1. innen',
	aufgaben: '- [x] fertig\n- [ ] offen\n  - [ ] innen',
	code: '```bash\necho "a  b" | grep \'x\'\n\n\tTab\n```',
	codezaun: '````md\n```js\n1\n```\n````',
	mermaid: '```mermaid\ngraph LR\n  A[pve] --> B[(nas)]\n```',
	tabelle: '| Port | Dienst |\n|---:|:--|\n| 8006 | `pve` |\n| 22 | **ssh** |',
	tabelleRohr: '| a |\n|---|\n| x \\| y |',
	zitat: '> Zitat\n>\n> zweiter Absatz',
	hinweis: '> [!WARNING]\n> Erst **sichern**.\n>\n> - a\n> - b',
	wiki: `Siehe [[${id}|pve-01]] und [[Fehlt noch]].`,
	wikiTabelle: `| Host |\n|---|\n| [[${id}\\|pve-01]] |`,
	baustein: `{{block:${id}}}`,
	bild: '![Rack vorne](/files/01a2b504-723f-7bf8-b9ef-17e574b907e1)',
	bildImText: 'vor ![x](/files/a) nach',
	linie: 'oben\n\n---\n\nunten'
};
for (const [name, md] of Object.entries(editable)) {
	test(`bearbeitbar: ${name}`, () => {
		assert.ok(!kinds(md).includes('rawBlock'), `Rohblock: ${JSON.stringify(toDoc(md))}`);
		assert.equal(meaning(toMarkdown(toDoc(md))), meaning(md));
	});
}

/** Was der Editor nicht kennt, muss unverändert überstehen. */
const preserved: Record<string, string> = {
	platzhalter: 'ssh root@<host> und <kein-tag>',
	html: '<details>\n<summary>Mehr</summary>\ninnen\n</details>',
	kommentar: '<!-- Notiz -->',
	fussnote: 'Text[^1]\n\n[^1]: Fußnote',
	verweise: 'Siehe [Doku][d].\n\n[d]: https://a.example "Titel"',
	frontmatter: '---\ntitle: x\n---\n\nText',
	eingerueckt: '    alter code\n    block',
	tabelleInListe: '- a\n\n  | x |\n  |---|\n  | 1 |',
	zweiListen: '- a\n- b\n\n<!-- -->\n\n- c'
};
for (const [name, md] of Object.entries(preserved)) test(`verlustfrei: ${name}`, () => assert.ok(isLossless(md), toMarkdown(toDoc(md))));

test('alles zusammen und stabil bei wiederholtem Umschalten', () => {
	const all = [...Object.values(editable), ...Object.values(preserved)].join('\n\nTrenner\n\n');
	assert.ok(isLossless(all));
	const once = toMarkdown(toDoc(all));
	assert.equal(toMarkdown(toDoc(once)), once);
});

test('leeres Dokument', () => assert.equal(toMarkdown(toDoc('')), ''));

/** Getippter Text darf beim Speichern nicht zu Formatierung werden. */
const typed = [
	'# kein Titel', '- kein Punkt', '+ plus', '1. keine Nummer', '> kein Zitat', '*kein* _Kursiv_ **fett**', '`kein code`', '<b>kein html</b>', 'ssh root@<host>',
	'[kein](link)', '![kein](bild)', '[[kein Wiki]]', '{{block:01a2b504-723f-7bf8-b9ef-17e574b907e1}}', '| a | b |', '---', '===', '~~~', '```', '&amp; &lt;', 'C:\\*\\x',
	'[!NOTE]', '~~weg~~', '    eingerückt', 'a  b', '[x] haken', '[a]: https://b.example', '10) x', 'https://a.example/a_b_c?x=*'
];
const paragraph = (text: string) => ({ type: 'paragraph', content: [{ type: 'text', text }] });
const plain = (md: string) => {
	const texts: string[] = [];
	const walk = (n: { type?: string; text?: string; marks?: unknown[]; content?: object[] }) => {
		if (n.type === 'text') {
			// Nackte Adressen werden in GFM immer zu Links, der sichtbare Text bleibt gleich.
			texts.push(n.marks?.length && !n.text?.startsWith('https://') ? `MARK(${n.text})` : (n.text ?? ''));
		} else if (!['doc', 'paragraph', 'tableCell', 'tableRow', 'table', 'tableHeader', 'listItem', 'bulletList', 'blockquote'].includes(n.type ?? '')) texts.push(`NODE(${n.type})`);
		n.content?.forEach(walk);
	};
	walk(toDoc(md));
	return texts.join('');
};
const wrappers: Record<string, (text: string) => object> = {
	Absatz: paragraph,
	Liste: (t) => ({ type: 'bulletList', content: [{ type: 'listItem', content: [paragraph(t)] }] }),
	Zitat: (t) => ({ type: 'blockquote', content: [paragraph(t)] }),
	Tabelle: (t) => ({ type: 'table', content: [{ type: 'tableRow', content: [{ type: 'tableHeader', content: [paragraph('k')] }] }, { type: 'tableRow', content: [{ type: 'tableCell', content: [paragraph(t)] }] }] })
};
for (const [where, wrap] of Object.entries(wrappers)) {
	test(`getippter Text bleibt Text: ${where}`, () => {
		const broken = typed.flatMap((text) => {
			const md = toMarkdown({ type: 'doc', content: [wrap(text)] });
			const back = plain(md).replace(/^k/, where === 'Tabelle' ? '' : 'k');
			const same = back.replace(/\s+/g, ' ').trim() === text.replace(/\s+/g, ' ').trim();
			return same ? [] : [`${text}  =>  ${md}  =>  ${back}`];
		});
		assert.deepEqual(broken, []);
	});
}
