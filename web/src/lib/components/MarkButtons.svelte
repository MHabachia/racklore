<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { api, type Marks } from '#lib/api/client.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';

	let { id }: { id: string } = $props();
	const node = untrack(() => id); // je Element neu erzeugt
	let marks = $state.raw<Marks | null>(null);

	onMount(async () => {
		try {
			marks = await api.marks(node);
		} catch (e) {
			console.error(e); // ohne Stand keine Knöpfe, die Seite bleibt lesbar
		}
	});

	// Der Server speichert beide Angaben zusammen. Nacheinander gesendet, gewinnt immer der letzte Klick.
	let queue = Promise.resolve();
	function set(next: Partial<Marks>) {
		if (!marks) return;
		const wanted = (marks = { ...marks, ...next });
		queue = queue.then(async () => {
			try {
				await api.setMarks(node, wanted.favorite, wanted.watching);
			} catch (e) {
				workspace.notice = errorText(e);
				marks = await api.marks(node).catch(() => null);
			}
		});
	}
</script>

{#if marks}
	<button class="icon" aria-pressed={marks.favorite} title={m.favorite()} aria-label={m.favorite()} onclick={() => set({ favorite: !marks!.favorite })}><Icon name="star" /></button>
	<button class="icon" aria-pressed={marks.watching} title={marks.inherited ? m.watch_inherited() : m.watch()} aria-label={marks.inherited ? m.watch_inherited() : m.watch()}
		onclick={() => set({ watching: !marks!.watching })}><Icon name="eye" /></button>
{/if}

<style>
	button { color: var(--muted); }
	button[aria-pressed='true'] { color: var(--accent); background: var(--raised); }
	button[aria-pressed='true'] :global(path) { fill: color-mix(in srgb, currentColor 35%, transparent); }
</style>
