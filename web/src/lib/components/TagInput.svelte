<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import Icon from './Icon.svelte';

	let { value = $bindable() }: { value: string[] } = $props();
	const uid = $props.id();
	let text = $state('');
	let known = $state.raw<string[]>([]);
	onMount(async () => {
		try {
			known = await api.tags();
		} catch (e) {
			console.error(e); // nur Vorschläge, das Feld funktioniert auch ohne
		}
	});

	// Wie auf dem Server: klein geschrieben, Leerzeichen werden zu Bindestrichen.
	function add() {
		const next = text.split(',').map((t) => t.trim().toLowerCase().replace(/^#+/, '').replace(/\s+/g, '-')).filter((t) => t && !value.includes(t));
		if (next.length) value = [...value, ...new Set(next)];
		text = '';
	}
	function keydown(event: KeyboardEvent) {
		if (event.key === 'Enter' || event.key === ',') {
			event.preventDefault();
			add();
		} else if (event.key === 'Backspace' && !text) value = value.slice(0, -1);
	}
</script>

<div>
	<label for={uid}>{m.tags()}</label>
	{#if value.length}
		<ul>
			{#each value as tag (tag)}
				<li>{tag}<button type="button" class="icon" aria-label={m.tag_remove({ tag })} onclick={() => (value = value.filter((t) => t !== tag))}><Icon name="close" size={12} /></button></li>
			{/each}
		</ul>
	{/if}
	<input id={uid} bind:value={text} onkeydown={keydown} onblur={add} list="{uid}-known" maxlength="200" placeholder={m.tags_hint()} autocomplete="off" />
	<datalist id="{uid}-known">{#each known.filter((t) => !value.includes(t)) as t (t)}<option value={t}></option>{/each}</datalist>
</div>

<style>
	ul { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 5px; }
	li { display: inline-flex; align-items: center; padding-left: 8px; border: 1px solid var(--line); border-radius: 10px; font-size: 12.5px; }
	li button { width: 24px; min-height: 24px; }
</style>
