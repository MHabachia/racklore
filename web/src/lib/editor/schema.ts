import { Node, type AnyExtension, type JSONContent, type MarkdownToken } from '@tiptap/core';
import CodeBlock from '@tiptap/extension-code-block';
import Image from '@tiptap/extension-image';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import Paragraph from '@tiptap/extension-paragraph';
import { TableKit } from '@tiptap/extension-table';
import StarterKit from '@tiptap/starter-kit';

export const calloutKinds = ['note', 'tip', 'important', 'warning', 'caution'] as const;
export type CalloutKind = (typeof calloutKinds)[number];

/** Hinweisbox in der Schreibweise von GitHub: "> [!NOTE]". */
export const Callout = Node.create({
	name: 'callout',
	group: 'block',
	content: 'block+',
	defining: true,
	addAttributes() {
		return { kind: { default: 'note', parseHTML: (el) => el.dataset.callout, renderHTML: (a) => ({ 'data-callout': a.kind }) } };
	},
	parseHTML: () => [{ tag: 'div[data-callout]' }],
	renderHTML: ({ HTMLAttributes }) => ['div', { ...HTMLAttributes, class: `callout ${HTMLAttributes['data-callout']}` }, 0],
	markdownTokenizer: {
		name: 'callout',
		level: 'block',
		start: (src) => src.search(/^ {0,3}> ?\[!/m),
		tokenize(src, _tokens, lexer) {
			const block = /^(?: {0,3}>[^\n]*(?:\n|$))+/.exec(src);
			const lines = block?.[0].replace(/\n$/, '').split('\n').map((l) => l.replace(/^ {0,3}> ?/, ''));
			const kind = lines && /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$/i.exec(lines[0]!)?.[1]?.toLowerCase();
			if (!block || !lines || !kind) return undefined;
			return { type: 'callout', raw: block[0], kind, tokens: lexer.blockTokens(lines.slice(1).join('\n')) };
		}
	},
	parseMarkdown: (token, h) => {
		const content = h.parseChildren(token.tokens ?? []);
		return h.createNode('callout', { kind: token.kind }, content.length ? content : [h.createNode('paragraph')]);
	},
	renderMarkdown: (node, h) => {
		const body = h.renderChildren(node.content ?? [], '\n\n');
		return `[!${String(node.attrs?.kind).toUpperCase()}]\n${body}`.split('\n').map((l) => (l ? `> ${l}` : '>')).join('\n');
	}
});

/** Verweis auf einen Eintrag: "[[id|Titel]]" oder, solange das Ziel fehlt, "[[Titel]]". */
export const WikiLink = Node.create({
	name: 'wikiLink',
	group: 'inline',
	inline: true,
	atom: true,
	addAttributes: () => ({ target: { default: '' }, title: { default: '' } }),
	parseHTML: () => [{ tag: 'span[data-wiki]', getAttrs: (el) => ({ target: el.dataset.wiki, title: el.textContent }) }],
	renderHTML: ({ node }) => ['span', { 'data-wiki': node.attrs.target, class: node.attrs.target ? 'wiki' : 'wiki missing' }, node.attrs.title],
	markdownTokenizer: {
		name: 'wikiLink',
		level: 'inline',
		start: '[[',
		tokenize(src) {
			const match = /^\[\[([^[\]\n]+)\]\]/.exec(src);
			if (!match) return undefined;
			const id = /^([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\|(.+)$/.exec(match[1]!);
			return { type: 'wikiLink', raw: match[0], target: id?.[1] ?? '', title: id?.[2] ?? match[1] };
		}
	},
	parseMarkdown: (token, h) => h.createNode('wikiLink', { target: token.target, title: token.title }),
	renderMarkdown: (node) => (node.attrs?.target ? `[[${node.attrs.target}|${node.attrs.title}]]` : `[[${node.attrs?.title}]]`)
});

/** Eingebundener Textbaustein: "{{block:id}}" allein in einer Zeile. */
export const Snippet = Node.create({
	name: 'snippet',
	group: 'block',
	atom: true,
	addAttributes: () => ({ ref: { default: '' } }),
	parseHTML: () => [{ tag: 'div[data-snippet]', getAttrs: (el) => ({ ref: el.dataset.snippet }) }],
	renderHTML: ({ node }) => ['div', { 'data-snippet': node.attrs.ref, class: 'snippet' }],
	markdownTokenizer: {
		name: 'snippet',
		level: 'block',
		start: (src) => src.search(/^\{\{block:/m),
		tokenize(src) {
			const match = /^\{\{block:([0-9a-f-]{36})\}\}[ \t]*(?:\n|$)/.exec(src);
			return match ? { type: 'snippet', raw: match[0], ref: match[1] } : undefined;
		}
	},
	parseMarkdown: (token, h) => h.createNode('snippet', { ref: token.ref }),
	renderMarkdown: (node) => `{{block:${node.attrs?.ref}}}`
});

/**
 * Maskiert, was am Zeilenanfang einen Block beginnen würde. Die Bibliothek kümmert sich nur
 * um Zeichen innerhalb der Zeile; getipptes "1. x" würde sonst beim Speichern zur Liste.
 */
export function escapeBlockStart(text: string): string {
	return text
		.replace(/https?:\/\/[^\s<>|]+/g, (url) => url.replace(/\\([_*~])/g, '$1'))
		.split('\n')
		.map((line) =>
			line
				.replace(/^[ \t]+/, '')
				.replace(/^(#{1,6}(?=\s|$)|[-+](?=\s|$)|-(?=[ \t]*-)|=+[ \t]*$)/, '\\$1')
				.replace(/^(\d{1,9})([.)])(?=\s|$)/, '$1\\$2')
				// Der Parser sucht ab dem zweiten Zeichen nach Blockanfängen, daher steht der Backslash innen.
				.replace(/^\{\{block:/, '{\\{block:')
		)
		.join('\n');
}

export const Text = Paragraph.extend({
	// Anders als im Original bleibt auch ein einzelnes Bild im Absatz, weil Bilder hier zum Text gehören.
	parseMarkdown: (token, h) => h.createNode('paragraph', undefined, h.parseInline(token.tokens ?? [])),
	renderMarkdown(node, helpers, context) {
		return escapeBlockStart(this.parent?.(node, helpers, context) ?? '');
	}
});

/** Der Zaun muss länger sein als jede Folge von Backticks im Code. */
export const Code = CodeBlock.extend({
	renderMarkdown: (node) => {
		const text = (node.content ?? []).map((n) => n.text ?? '').join('');
		const longest = Math.max(2, ...(text.match(/`{3,}/g) ?? []).map((run) => run.length));
		const fence = '`'.repeat(longest + 1);
		return `${fence}${node.attrs?.language ?? ''}\n${text}\n${fence}`;
	}
});

/** Bewahrt Markdown, das der Editor nicht darstellen kann, Zeichen für Zeichen auf. */
export const RawBlock = Node.create({
	name: 'rawBlock',
	group: 'block',
	atom: true,
	addAttributes: () => ({ text: { default: '' } }),
	parseHTML: () => [{ tag: 'pre[data-raw]', getAttrs: (el) => ({ text: el.textContent }) }],
	renderHTML: ({ node }) => ['pre', { 'data-raw': '', class: 'raw' }, node.attrs.text],
	renderMarkdown: (node) => String(node.attrs?.text ?? '')
});

/** Nur was sich in Markdown ausdrücken lässt; Unterstreichen etwa gehört nicht dazu. */
export const schemaExtensions = (replace: AnyExtension[] = []): AnyExtension[] => {
	const own = [Text, Code, Callout, WikiLink, Snippet, RawBlock, Image.configure({ inline: true }), TaskList, TaskItem.configure({ nested: true })];
	const names = new Set(replace.map((e) => e.name));
	return [
		StarterKit.configure({
			underline: false,
			codeBlock: false,
			paragraph: false,
			link: { openOnClick: false, autolink: false, protocols: ['ssh', 'sftp', 'ftp', 'smb', 'nfs', 'rdp', 'vnc'] }
		}),
		TableKit.configure({ table: { resizable: false } }),
		...own.filter((e) => !names.has(e.name)),
		...replace
	];
};

export type { JSONContent, MarkdownToken };
