import type { ChainedCommands } from '@tiptap/core';
import type { LibraryItem } from '#lib/api/client.ts';
import { m } from '#lib/paraglide/messages.js';
import { toDoc } from './markdown.ts';
import { calloutKinds, type CalloutKind } from './schema.ts';

/** Ein Slash-Befehl für beide Editoren. In markdown markiert ${} die Cursorposition. */
export interface Command {
	id: string;
	label: string;
	words: string;
	markdown: string;
	run: (chain: ChainedCommands) => ChainedCommands;
}

export const calloutLabel = (kind: CalloutKind) =>
	({ note: m.callout_note, tip: m.callout_tip, important: m.callout_important, warning: m.callout_warning, caution: m.callout_caution })[kind]();

export const tableTemplate = '| ${} |  |  |\n| --- | --- | --- |\n|  |  |  |\n|  |  |  |\n';

export function builtinCommands(): Command[] {
	const code = (language: string, text: string) => (c: ChainedCommands) =>
		c.insertContent({ type: 'codeBlock', attrs: { language }, content: text ? [{ type: 'text', text }] : [] });
	return [
		{ id: 'h1', label: m.cmd_h1(), words: 'h1 heading überschrift', markdown: '# ${}', run: (c) => c.setNode('heading', { level: 1 }) },
		{ id: 'h2', label: m.cmd_h2(), words: 'h2 heading überschrift', markdown: '## ${}', run: (c) => c.setNode('heading', { level: 2 }) },
		{ id: 'h3', label: m.cmd_h3(), words: 'h3 heading überschrift', markdown: '### ${}', run: (c) => c.setNode('heading', { level: 3 }) },
		{ id: 'bullet', label: m.cmd_bullet(), words: 'list liste ul', markdown: '- ${}', run: (c) => c.toggleBulletList() },
		{ id: 'ordered', label: m.cmd_ordered(), words: 'list liste ol', markdown: '1. ${}', run: (c) => c.toggleOrderedList() },
		{ id: 'task', label: m.cmd_task(), words: 'todo checkbox checkliste', markdown: '- [ ] ${}', run: (c) => c.toggleTaskList() },
		{ id: 'code', label: m.cmd_code(), words: 'code bash yaml', markdown: '```${}\n\n```', run: code('', '') },
		{ id: 'mermaid', label: m.cmd_mermaid(), words: 'mermaid diagramm diagram flowchart', markdown: '```mermaid\nflowchart LR\n  A[${Router}] --> B[Switch]\n```', run: code('mermaid', 'flowchart LR\n  A[Router] --> B[Switch]') },
		{ id: 'table', label: m.cmd_table(), words: 'table tabelle', markdown: tableTemplate, run: (c) => c.insertTable({ rows: 3, cols: 3, withHeaderRow: true }) },
		...calloutKinds.map((kind) => ({
			id: kind,
			label: calloutLabel(kind),
			words: `callout hinweisbox ${kind}`,
			markdown: `> [!${kind.toUpperCase()}]\n> \${}`,
			run: (c: ChainedCommands) => c.wrapIn('callout', { kind })
		})),
		{ id: 'quote', label: m.cmd_quote(), words: 'quote blockquote zitat', markdown: '> ${}', run: (c) => c.toggleBlockquote() },
		{ id: 'line', label: m.cmd_line(), words: 'hr trennlinie divider', markdown: '---\n', run: (c) => c.setHorizontalRule() }
	];
}

/** Bausteine werden als Verweis eingebunden, Vorlagen als Text übernommen. */
export const libraryCommands = (items: LibraryItem[]): (Command & { literal: true })[] =>
	items.map((i) => {
		const markdown = i.kind === 'snippet' ? `{{block:${i.id}}}\n` : i.body;
		return {
			id: i.id,
			literal: true,
			label: i.kind === 'snippet' ? m.cmd_snippet({ name: i.name }) : m.cmd_template({ name: i.name }),
			words: 'baustein snippet vorlage template',
			markdown,
			run: (c) => c.insertContent(toDoc(markdown).content ?? [])
		};
	});
