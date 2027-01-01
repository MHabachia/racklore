import { getSchema } from '@tiptap/core';
import { MarkdownManager } from '@tiptap/markdown';
import { schemaExtensions, type JSONContent } from './schema.ts';

const extensions = schemaExtensions();
const manager = new MarkdownManager({ extensions });
const schema = getSchema(extensions);
// Unveränderter GFM-Parser als unabhängiger Maßstab für "gleicher Inhalt".
const reference = new MarkdownManager({ extensions: [] }).instance;

/**
 * Bedeutung eines Markdown-Textes als vergleichbarer String. Außerhalb von Codeblöcken zählen
 * Leerraum und die Unterscheidung zwischen engen und weiten Listen nicht als Inhalt.
 */
export function meaning(markdown: string): string {
	const html = reference.parse(markdown, { async: false, gfm: true });
	return html
		.split(/(<pre>[\s\S]*?<\/pre>)/)
		.map((part, i) =>
			i % 2
				? part
				: part
						.replace(/<\/p>\s*(?=<\/li>)/g, '')
						.replace(/(<li>(?:\s*<input[^>]*>)?)\s*<p>/g, '$1')
						.replace(/\s+/g, ' ')
						.replace(/ ?(<\/?(?:p|ul|ol|li|table|thead|tbody|tr|th|td|blockquote|h[1-6]|hr|br)\b[^>]*>) ?/g, '$1')
		)
		.join('')
		.trim();
}

const join = (blocks: string[]) => blocks.map((b) => b.replace(/^\n+|\s+$/g, '')).filter(Boolean).join('\n\n');

export const toMarkdown = (doc: JSONContent): string => {
	const blocks: string[] = [];
	let previous = '';
	for (const node of doc.content ?? []) {
		const text = manager.serialize({ type: 'doc', content: [node] });
		// Zwei gleichartige Listen hintereinander würden sonst zu einer verschmelzen.
		if (node.type === previous && /List$/.test(previous)) blocks.push('<!-- -->');
		blocks.push(text);
		previous = node.type ?? '';
	}
	return join(blocks);
};

/** Wandelt Markdown blockweise um. Was der Editor nicht bedeutungsgleich zurückschreibt, wird zum Rohblock. */
export function toDoc(markdown: string): JSONContent {
	const content: JSONContent[] = [];
	for (const token of reference.lexer(markdown, { gfm: true })) {
		if (token.type === 'space') continue;
		const raw = token.raw.replace(/^\n+|\n+$/g, '');
		const nodes = parseBlock(raw);
		// Verweise der Form [Text][name] stehen erst im ganzen Dokument fest, daher der Vergleich mit dessen Token.
		const expected = reference.parser([token]);
		const alone = reference.parse(raw, { async: false, gfm: true });
		if (nodes && expected === alone) content.push(...nodes);
		else content.push({ type: 'rawBlock', attrs: { text: raw } });
	}
	return { type: 'doc', content: content.length ? content : [{ type: 'paragraph' }] };
}

function parseBlock(raw: string): JSONContent[] | null {
	const nodes = manager.parse(raw).content ?? [];
	try {
		schema.nodeFromJSON({ type: 'doc', content: nodes }).check();
	} catch {
		return null; // Der Editor könnte den Block nicht laden, er bleibt als Rohblock erhalten.
	}
	if (!nodes.length || meaning(toMarkdown({ type: 'doc', content: nodes })) !== meaning(raw)) return null;
	return nodes;
}

/** Letzte Prüfung vor dem Wechsel in den visuellen Editor. */
export function isLossless(markdown: string): boolean {
	return meaning(toMarkdown(toDoc(markdown))) === meaning(markdown);
}
