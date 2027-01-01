<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { uploads } from '#lib/uploads.svelte.ts';
	import { isLossless } from './markdown.ts';
	import MarkdownEditor from './MarkdownEditor.svelte';
	import VisualEditor from './VisualEditor.svelte';

	/** entryId: Eintrag, dem hochgeladene Dateien gehören; ohne ihn landen sie in der Dateiablage. */
	let { value = $bindable(), label, entryId = '' }: { value: string; label: string; entryId?: string } = $props();

	let picker: HTMLInputElement;
	let editor = $state<{ insert: (markdown: string) => void }>();

	async function attach(files: File[]) {
		const done = await uploads.add(files, { entry: entryId });
		const text = done.map((f) => `${f.view === 'image' ? '!' : ''}[${f.name.replace(/[[\]\\]/g, '_')}](/files/${f.id})`);
		if (text.length) editor?.insert(text.join('\n\n'));
	}

	const KEY = 'racklore-editor';
	function preferred(): 'visual' | 'markdown' {
		try {
			return localStorage.getItem(KEY) === 'markdown' ? 'markdown' : 'visual';
		} catch {
			return 'visual'; // gesperrter Speicher
		}
	}

	// svelte-ignore state_referenced_locally
	let blocked = $state(preferred() === 'visual' && !isLossless(value));
	// svelte-ignore state_referenced_locally
	let mode = $state<'visual' | 'markdown'>(blocked ? 'markdown' : preferred());

	function choose(next: 'visual' | 'markdown') {
		if (next === mode) return;
		blocked = next === 'visual' && !isLossless(value);
		if (blocked) return;
		mode = next;
		try {
			localStorage.setItem(KEY, next);
		} catch {
			// Ohne Speicher gilt die Wahl nur für diesen Editor.
		}
	}
</script>

<div class="editor">
	<div class="head">
		<div class="modes" role="group" aria-label={m.editor_mode()}>
			<button type="button" aria-pressed={mode === 'visual'} onclick={() => choose('visual')}>{m.mode_visual()}</button>
			<button type="button" aria-pressed={mode === 'markdown'} onclick={() => choose('markdown')}>Markdown</button>
		</div>
		<span class="muted">{m.editor_hint()}</span>
		<button type="button" onclick={() => picker.click()}><Icon name="upload" />{m.attach()}</button>
		<input type="file" multiple hidden bind:this={picker} onchange={() => { void attach([...(picker.files ?? [])]); picker.value = ''; }} />
	</div>
	{#if blocked}<p class="blocked" role="status">{m.mode_blocked()}</p>{/if}
	{#if mode === 'visual'}
		<VisualEditor bind:this={editor} {value} {label} onchange={(v) => (value = v)} onfiles={attach} onpick={() => picker.click()} />
	{:else}
		<MarkdownEditor bind:this={editor} {value} {label} onchange={(v) => (value = v)} onfiles={attach} onpick={() => picker.click()} />
	{/if}
</div>

<style>
	.editor { border: 1px solid var(--control); border-radius: var(--radius); }
	.editor:focus-within { border-color: var(--accent); }
	.head { border-radius: var(--radius) var(--radius) 0 0; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 12px; padding: 4px; border-bottom: 1px solid var(--line); background: var(--panel); font-size: 12.5px; }
	.modes { display: flex; gap: 2px; }
	.modes button { background: none; color: var(--muted); }
	.modes button[aria-pressed='true'] { background: var(--raised); color: var(--text); }
	.blocked { padding: 8px 12px; border-bottom: 1px solid var(--line); }
</style>
