<script lang="ts">
	import { Editor, type ChainedCommands } from '@tiptap/core';
	import { Fragment, Slice } from '@tiptap/pm/model';
	import { onMount, tick } from 'svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { ApiError } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { droppedFiles, hasFiles, pastedFiles } from '#lib/transfer.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import { builtinCommands, calloutLabel, libraryCommands } from './commands.ts';
	import { toDoc, toMarkdown } from './markdown.ts';
	import { interactive } from './nodes.ts';
	import { calloutKinds, schemaExtensions } from './schema.ts';
	import { findTrigger, rank, type Trigger } from './suggest.ts';

	interface Props {
		value: string;
		label: string;
		onchange: (markdown: string) => void;
		/** Lädt Dateien hoch und fügt sie danach über insert() ein. */
		onfiles: (files: File[]) => void;
		onpick: () => void;
	}
	let { value, label, onchange, onfiles, onpick }: Props = $props();

	type Item = { id: string; label: string; hint?: string; run: (c: ChainedCommands) => ChainedCommands };
	type Popup = Trigger & { from: number; to: number; x: number; y: number };

	const uid = $props.id();
	const commands = $derived([...builtinCommands(), { id: 'file', label: m.attach(), words: 'datei file upload bild image anhang', run: (c: ChainedCommands) => (onpick(), c) }, ...libraryCommands(workspace.library)]);
	const entries = $derived(workspace.nodes.filter((n) => n.kind === 'entry'));

	let editor = $state.raw<Editor>();
	let version = $state(0); // zählt Transaktionen, damit die Leiste den Zustand des Editors zeigt
	let popup = $state.raw<Popup | null>(null);
	let selected = $state(0);
	let dismissed = -1;
	let linking = $state<{ url: string } | null>(null);
	let list = $state<HTMLElement>();

	const items = $derived.by((): Item[] => {
		if (!popup) return [];
		if (popup.kind === 'slash') return rank(commands, popup.query, (c) => `${c.label} ${c.words}`, 30);
		const title = popup.query.trim();
		const found: Item[] = rank(entries, title, (n) => n.title).map((n) => ({
			id: n.id,
			label: n.title,
			hint: workspace.byId.get(n.parentId)?.title,
			run: (c) => c.insertContent({ type: 'wikiLink', attrs: { target: n.id, title: n.title } })
		}));
		if (title && !found.some((i) => i.label.toLowerCase() === title.toLowerCase()))
			found.push({ id: 'open', label: title, hint: m.link_open(), run: (c) => c.insertContent({ type: 'wikiLink', attrs: { target: '', title } }) });
		return found;
	});
	const active = $derived.by(() => {
		void version;
		const is = (name: string, attrs?: object) => editor?.isActive(name, attrs) ?? false;
		return {
			bold: is('bold'), italic: is('italic'), strike: is('strike'), code: is('code'), link: is('link'), table: is('table'),
			bullet: is('bulletList'), ordered: is('orderedList'), task: is('taskList'),
			callout: editor?.getAttributes('callout').kind as string | undefined,
			block: is('codeBlock') ? 'code' : ([1, 2, 3, 4].find((level) => is('heading', { level }))?.toString() ?? '')
		};
	});

	let timer: ReturnType<typeof setTimeout> | undefined;
	function flush() {
		if (timer === undefined || !editor) return;
		clearTimeout(timer);
		timer = undefined;
		onchange(toMarkdown(editor.getJSON()));
	}

	function locate(e: Editor) {
		const { $from: from, empty } = e.state.selection;
		const trigger = empty && from.parent.isTextblock && !from.parent.type.spec.code ? findTrigger(from.parent.textBetween(0, from.parentOffset, '\n', '\ufffc')) : null;
		const start = trigger ? from.pos - trigger.length : -1;
		if (!trigger || start === dismissed || !e.isFocused) {
			if (!trigger) dismissed = -1;
			popup = null;
			return;
		}
		if (popup?.query !== trigger.query) selected = 0;
		const at = e.view.coordsAtPos(start);
		const below = at.bottom + 270 < innerHeight || at.top < 270;
		popup = { ...trigger, from: start, to: from.pos, x: Math.min(at.left, innerWidth - 300), y: below ? at.bottom + 4 : Math.max(4, at.top - 266) };
	}

	function choose(item: Item) {
		if (!popup || !editor) return;
		const { from, to } = popup;
		popup = null;
		item.run(editor.chain().focus().deleteRange({ from, to })).run();
	}

	function onkey(event: KeyboardEvent): boolean {
		if (!popup || !items.length || event.isComposing) return false;
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			selected = (selected + (event.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length;
			void tick().then(() => list?.children[selected]?.scrollIntoView({ block: 'nearest' }));
		} else if (event.key === 'Enter' || event.key === 'Tab') {
			choose(items[selected]!);
		} else if (event.key === 'Escape') {
			dismissed = popup.from;
			popup = null;
		} else return false;
		return true;
	}

	function mount(el: HTMLElement) {
		// Startwert: Spätere Änderungen von außen setzen den Editor über {#key} neu auf.
		const e = new Editor({
			element: el,
			injectCSS: false, // CSP, siehe app.css
			extensions: schemaExtensions(interactive),
			content: toDoc(value),
			editorProps: {
				attributes: { class: 'prose', role: 'textbox', 'aria-multiline': 'true', 'aria-label': label },
				handlePaste: (_, event) => {
					const files = pastedFiles(event.clipboardData);
					if (files.length) onfiles(files);
					return files.length > 0;
				},
				handleDrop: (view, event, _slice, moved) => {
					if (moved || !hasFiles(event.dataTransfer)) return false;
					const at = view.posAtCoords({ left: event.clientX, top: event.clientY });
					if (at) e.commands.setTextSelection(at.pos);
					onfiles(droppedFiles(event.dataTransfer));
					event.preventDefault();
					return true;
				},
				handleKeyDown: (_, event) => onkey(event),
				// Eingefügter Text darf Markdown enthalten, mit Umschalt bleibt er wörtlich.
				clipboardTextParser: (text, _context, plain, view) => {
					const doc = plain
						? { type: 'doc', content: text.split(/\r?\n/).map((l) => ({ type: 'paragraph', content: l ? [{ type: 'text', text: l }] : [] })) }
						: toDoc(text.replace(/\r\n/g, '\n'));
					return Slice.maxOpen(Fragment.from(view.state.schema.nodeFromJSON(doc).content));
				}
			},
			onUpdate: () => {
				clearTimeout(timer);
				timer = setTimeout(flush, 300);
			},
			// Verzögert, weil der Abbau des Editors selbst noch eine Transaktion auslöst. Svelte
			// verbietet in dem Moment Zustandsänderungen.
			onTransaction: ({ editor: e }) =>
				queueMicrotask(() => {
					if (e.isDestroyed) return;
					version++;
					locate(e);
				}),
			onBlur: () => {
				queueMicrotask(() => (popup = null));
				flush();
			}
		});
		editor = e;
	}

	let host: HTMLElement;
	onMount(() => {
		mount(host);
		return () => {
			flush();
			editor?.destroy();
		};
	});

	$effect(() => {
		const dom = editor?.view.dom;
		if (!dom) return;
		if (popup && items.length) {
			dom.setAttribute('aria-controls', `${uid}-list`);
			dom.setAttribute('aria-activedescendant', `${uid}-${selected}`);
		} else {
			dom.removeAttribute('aria-controls');
			dom.removeAttribute('aria-activedescendant');
		}
	});

	export function insert(markdown: string) {
		editor?.chain().focus().insertContent(toDoc(markdown).content ?? []).run();
	}

	const run = (fn: (c: ChainedCommands) => ChainedCommands) => editor && fn(editor.chain().focus()).run();

	function setBlock(kind: string) {
		if (kind === 'code') run((c) => c.setNode('codeBlock'));
		else if (kind) run((c) => c.setNode('heading', { level: Number(kind) }));
		else run((c) => c.setNode('paragraph'));
	}

	async function setLink() {
		const url = linking!.url.trim();
		if (!url) return void run((c) => c.extendMarkRange('link').unsetLink());
		const href = /^([a-z][a-z0-9+.-]*:|\/|#)/i.test(url) ? url : `https://${url}`;
		const done = editor!.state.selection.empty && !active.link
			? run((c) => c.insertContent({ type: 'text', text: url, marks: [{ type: 'link', attrs: { href } }] }))
			: run((c) => c.extendMarkRange('link').setLink({ href }));
		if (!done) throw new ApiError(422, 'validation', { url: 'invalid_url' });
	}
</script>

{#snippet toggle(on: boolean, name: string, text: string, fn: (c: ChainedCommands) => ChainedCommands, style = '')}
	<button type="button" class={['tool', style]} aria-pressed={on} title={name} aria-label={name} onclick={() => run(fn)}>{text}</button>
{/snippet}

<div class="toolbar" role="toolbar" aria-label={m.formatting()}>
	<select aria-label={m.paragraph_style()} value={active.block} onchange={(e) => setBlock(e.currentTarget.value)}>
		<option value="">{m.paragraph()}</option>
		<option value="1">{m.cmd_h1()}</option>
		<option value="2">{m.cmd_h2()}</option>
		<option value="3">{m.cmd_h3()}</option>
		{#if active.block === '4'}<option value="4">{m.cmd_h4()}</option>{/if}
		<option value="code">{m.cmd_code()}</option>
	</select>
	{@render toggle(active.bold, m.bold(), 'B', (c) => c.toggleBold(), 'b')}
	{@render toggle(active.italic, m.italic(), 'I', (c) => c.toggleItalic(), 'i')}
	{@render toggle(active.strike, m.strike(), 'S', (c) => c.toggleStrike(), 's')}
	{@render toggle(active.code, m.inline_code(), '<>', (c) => c.toggleCode(), 'mono')}
	<button type="button" class="tool text" aria-pressed={active.link} onclick={() => (linking = { url: String(editor?.getAttributes('link').href ?? '') })}>{m.link()}</button>
	{@render toggle(active.bullet, m.cmd_bullet(), '•', (c) => c.toggleBulletList())}
	{@render toggle(active.ordered, m.cmd_ordered(), '1.', (c) => c.toggleOrderedList())}
	{@render toggle(active.task, m.cmd_task(), '☑', (c) => c.toggleTaskList())}
	{#if active.callout}
		<select aria-label={m.callout()} value={active.callout} onchange={(e) => { const kind = e.currentTarget.value; run((c) => (kind ? c.updateAttributes('callout', { kind }) : c.lift('callout'))); }}>
			{#each calloutKinds as k (k)}<option value={k}>{calloutLabel(k)}</option>{/each}
			<option value="">{m.callout_remove()}</option>
		</select>
	{/if}
	{#if active.table}
		<span class="group" role="group" aria-label={m.cmd_table()}>
			<button type="button" class="tool text" onclick={() => run((c) => c.addRowAfter())}>{m.row_add()}</button>
			<button type="button" class="tool text" onclick={() => run((c) => c.addColumnAfter())}>{m.column_add()}</button>
			<button type="button" class="tool text" onclick={() => run((c) => c.deleteRow())}>{m.row_remove()}</button>
			<button type="button" class="tool text" onclick={() => run((c) => c.deleteColumn())}>{m.column_remove()}</button>
			<button type="button" class="tool text" onclick={() => run((c) => c.deleteTable())}>{m.table_remove()}</button>
		</span>
	{/if}
</div>
<div class="surface" bind:this={host}></div>

{#if popup && items.length}
	<div class="popup" id="{uid}-list" role="listbox" aria-label={popup.kind === 'slash' ? m.commands() : m.entry()} bind:this={list}
		style:left="{popup.x}px" style:top="{popup.y}px">
		{#each items as item, i (item.id)}
			<!-- Die Tastatur bedient die Liste über den Editor, siehe onkey. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div role="option" tabindex="-1" id="{uid}-{i}" aria-selected={i === selected} onmousedown={(e) => e.preventDefault()} onclick={() => choose(item)}>
				<span>{item.label}</span>{#if item.hint}<span class="muted">{item.hint}</span>{/if}
			</div>
		{/each}
	</div>
{/if}

{#if linking}
	<Dialog title={m.link()} submit={m.apply()} onsubmit={setLink} onclose={() => { linking = null; editor?.commands.focus(); }}>
		{#snippet children(errors)}
			<TextField label={m.link_url()} bind:value={() => linking?.url ?? '', (v) => (linking = { url: v })} hint={m.link_hint()} error={errors.url} autocomplete="off" />
		{/snippet}
	</Dialog>
{/if}

<style>
	.toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 2px; padding: 4px; border-bottom: 1px solid var(--line); background: var(--panel); }
	.toolbar select { width: auto; border-color: transparent; background: transparent; }
	.tool { min-width: 30px; padding: 0 6px; background: none; }
	.tool:hover { background: var(--raised); }
	.tool[aria-pressed='true'] { background: var(--raised); color: var(--accent); }
	.b { font-weight: 700; } .i { font-style: italic; } .s { text-decoration: line-through; }
	.group { display: inline-flex; flex-wrap: wrap; border-left: 1px solid var(--line); margin-left: 4px; padding-left: 4px; }
	.surface { padding: 14px 16px; }
	.surface :global(.ProseMirror) { min-height: 360px; outline: none; }
	.popup { position: fixed; z-index: 15; width: 290px; max-height: 262px; overflow-y: auto; padding: 4px; border: 1px solid var(--line); border-radius: 12px; background: var(--pop); box-shadow: var(--shadow); }
	.popup > div { display: flex; justify-content: space-between; gap: 12px; padding: 4px 8px; border-radius: 2px; cursor: pointer; }
	.popup > div:hover { background: var(--raised); }
	.popup > div[aria-selected='true'] { background: var(--raised); box-shadow: inset 3px 0 var(--accent); }
	.popup span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
