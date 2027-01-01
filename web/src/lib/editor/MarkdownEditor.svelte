<script lang="ts">
	import { autocompletion, completionKeymap, snippet, type CompletionContext, type CompletionResult } from '@codemirror/autocomplete';
	import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
	import { markdown, markdownKeymap, markdownLanguage } from '@codemirror/lang-markdown';
	import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
	import { EditorState } from '@codemirror/state';
	import { drawSelection, EditorView, keymap } from '@codemirror/view';
	import { tags as t } from '@lezer/highlight';
	import { onMount } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { droppedFiles, hasFiles, pastedFiles } from '#lib/transfer.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import { builtinCommands, libraryCommands } from './commands.ts';
	import { findTrigger, rank } from './suggest.ts';

	interface Props {
		value: string;
		label: string;
		onchange: (markdown: string) => void;
		onfiles: (files: File[]) => void;
		onpick: () => void;
	}
	let { value, label, onchange, onfiles, onpick }: Props = $props();
	let host: HTMLElement;
	let view: EditorView | undefined;

	export function insert(markdown: string) {
		if (!view) return;
		view.dispatch(view.state.replaceSelection(markdown));
		view.focus();
	}

	const style = HighlightStyle.define([
		{ tag: t.heading, fontWeight: '600', color: 'var(--accent)' },
		{ tag: t.strong, fontWeight: '600' },
		{ tag: t.emphasis, fontStyle: 'italic' },
		{ tag: t.strikethrough, textDecoration: 'line-through' },
		{ tag: [t.link, t.url], color: 'var(--info)' },
		{ tag: t.monospace, color: 'var(--ok)' },
		{ tag: [t.processingInstruction, t.quote, t.contentSeparator, t.labelName], color: 'var(--muted)' }
	]);

	function complete(context: CompletionContext): CompletionResult | null {
		const line = context.state.doc.lineAt(context.pos);
		const trigger = findTrigger(line.text.slice(0, context.pos - line.from));
		if (!trigger) return null;
		const from = context.pos - trigger.length;
		if (trigger.kind === 'link') {
			const inTable = line.text.trimStart().startsWith('|');
			return {
				from, filter: false,
				options: rank(workspace.nodes.filter((n) => n.kind === 'entry'), trigger.query, (n) => n.title).map((n) => ({
					label: n.title,
					detail: workspace.byId.get(n.parentId)?.title,
					apply: `[[${n.id}${inTable ? '\\|' : '|'}${n.title.replace(/[[\]|]/g, ' ')}]]`
				}))
			};
		}
		const attach = { label: m.attach(), words: 'datei file upload bild image anhang' };
		return {
			from, filter: false,
			options: rank([...builtinCommands(), attach, ...libraryCommands(workspace.library)], trigger.query, (c) => `${c.label} ${c.words}`, 30).map((c) => ({
				label: c.label,
				apply: 'markdown' in c ? ('literal' in c ? c.markdown : snippet(c.markdown)) : (v: EditorView, _: unknown, start: number, end: number) => {
					v.dispatch({ changes: { from: start, to: end } });
					onpick();
				}
			}))
		};
	}

	onMount(() => {
		// CodeMirror schreibt eigene Stile. Im Schattenbaum nutzt es dafür adoptedStyleSheets,
		// und die CSP der Anwendung kann Inline-Stile weiter verbieten.
		const root = host.attachShadow({ mode: 'open' });
		view = new EditorView({
			root,
			parent: root,
			state: EditorState.create({
				doc: value,
				extensions: [
					history(), drawSelection(), EditorView.lineWrapping,
					markdown({ base: markdownLanguage }), syntaxHighlighting(style),
					autocompletion({ override: [complete], icons: false }),
					keymap.of([...completionKeymap, ...markdownKeymap, ...defaultKeymap, ...historyKeymap, indentWithTab]),
					EditorState.phrases.of({ Completions: m.commands() }),
					EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'true' }),
					EditorView.domEventHandlers({
						paste: (event) => {
							const files = pastedFiles(event.clipboardData);
							if (files.length) onfiles(files);
							return files.length > 0;
						},
						drop: (event, v) => {
							if (!hasFiles(event.dataTransfer)) return false;
							const at = v.posAtCoords({ x: event.clientX, y: event.clientY });
							if (at !== null) v.dispatch({ selection: { anchor: at } });
							onfiles(droppedFiles(event.dataTransfer));
							event.preventDefault();
							return true;
						}
					}),
					EditorView.updateListener.of((u) => {
						if (u.docChanged) onchange(u.state.doc.toString());
					}),
					EditorView.theme({
						'&': { minHeight: '420px', color: 'var(--text)' },
						'&.cm-focused': { outline: 'none' },
						'.cm-scroller': { fontFamily: 'var(--mono)', fontSize: '13px', lineHeight: '1.6' },
						'.cm-content': { padding: '14px 12px', caretColor: 'var(--text)' },
						'.cm-cursor': { borderLeftColor: 'var(--text)' },
						'&.cm-focused .cm-selectionBackground, .cm-selectionBackground': { background: 'color-mix(in srgb, var(--info) 35%, transparent) !important' },
						'.cm-tooltip': { border: '1px solid var(--control)', borderRadius: '4px', background: 'var(--panel)', color: 'var(--text)' },
						'.cm-tooltip.cm-tooltip-autocomplete > ul': { fontFamily: 'var(--sans)', maxHeight: '260px' },
						'.cm-tooltip.cm-tooltip-autocomplete > ul > li': { padding: '4px 10px' },
						'.cm-tooltip-autocomplete ul li[aria-selected]': { background: 'var(--raised)', color: 'var(--text)', boxShadow: 'inset 3px 0 var(--accent)' },
						'.cm-completionDetail': { color: 'var(--muted)', fontStyle: 'normal' }
					})
				]
			})
		});
		return () => {
			view?.destroy();
			view = undefined;
		};
	});
</script>

<div bind:this={host}></div>
