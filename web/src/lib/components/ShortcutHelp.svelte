<script lang="ts">
	import { commands, showKeys, type Command } from '#lib/commands.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';

	let { list, onclose }: { list: Command[]; onclose: () => void } = $props();
	const uid = $props.id();
	const fixed = $derived([
		{ keys: 'mod+k', label: m.palette() },
		{ keys: 'mod+s', label: m.save() },
		{ keys: '?', label: m.shortcuts() },
		...list.filter((c) => c.keys && c.keys !== '?').map((c) => ({ keys: c.keys!, label: c.label }))
	]);
	function show(el: HTMLDialogElement) {
		el.showModal();
	}
</script>

<dialog {@attach show} {onclose} aria-labelledby={uid}>
	<form method="dialog" class="stack">
		<h2 id={uid}>{m.shortcuts()}</h2>
		<dl>{#each fixed as s (s.keys + s.label)}<div><dt>{#each showKeys(s.keys).split(' ') as k, i (i)}<kbd>{k}</kbd>{/each}</dt><dd>{s.label}</dd></div>{/each}</dl>
		<p class="muted">{m.shortcuts_tree()}</p>
		<label class="check"><input type="checkbox" checked={commands.single} onchange={(e) => commands.setSingle(e.currentTarget.checked)} />{m.shortcuts_single()}</label>
		<div class="actions end"><button class="primary">{m.close()}</button></div>
	</form>
</dialog>

<style>
	dialog { width: min(560px, calc(100vw - 24px)); padding: 18px; border: 1px solid var(--line); border-radius: 12px; background: var(--pop); color: var(--text); }
	dialog::backdrop { background: var(--scrim); }
	h2 { font-size: 17px; }
	dl { columns: 2 220px; column-gap: 28px; }
	dl div { display: flex; align-items: center; gap: 10px; min-height: 30px; break-inside: avoid; border-bottom: 1px solid var(--line); }
	dt { display: flex; gap: 4px; min-width: 72px; }
	.check { display: flex; align-items: center; gap: 8px; color: var(--text); font-size: 14px; }
</style>
