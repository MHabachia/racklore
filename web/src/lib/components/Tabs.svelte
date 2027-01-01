<script lang="ts" generics="T extends string">
	import { tick } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	/** Die Inhalte tragen role="tabpanel", id="panel-…" und aria-labelledby="tab-…". */
	let { items, value = $bindable() }: { items: { id: T; label: string; count?: number }[]; value: T } = $props();
	let list = $state<HTMLElement>();

	async function keydown(event: KeyboardEvent) {
		const at = items.findIndex((i) => i.id === value);
		const next = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: items.length - 1 }[event.key];
		if (next === undefined) return;
		event.preventDefault();
		value = items[(next + items.length) % items.length]!.id;
		await tick();
		list?.querySelector<HTMLElement>('[aria-selected=true]')?.focus();
	}
</script>

<div class="tabs" role="tablist" aria-label={m.sections()} tabindex="-1" bind:this={list} onkeydown={keydown}>
	{#each items as t (t.id)}
		<button role="tab" id="tab-{t.id}" aria-controls="panel-{t.id}" aria-selected={t.id === value} tabindex={t.id === value ? 0 : -1} onclick={() => (value = t.id)}>
			{t.label}{#if t.count}<span class="count">{t.count}</span>{/if}
		</button>
	{/each}
</div>

<style>
	.tabs { display: flex; gap: 4px; overflow-x: auto; border-bottom: 1px solid var(--line); scrollbar-width: none; }
	button { flex: none; min-height: 40px; padding: 0 12px; border: 0; border-bottom: 2px solid transparent; border-radius: 0; background: none; color: var(--muted); font-size: 14px; }
	button:hover:not(:disabled) { background: none; color: var(--text); }
	button:focus-visible { outline-offset: -2px; }
	[aria-selected='true'] { border-color: var(--accent); color: var(--text); }
	.count { padding: 0 7px; border-radius: 9px; background: var(--raised); color: var(--muted); font-size: 12px; line-height: 18px; font-variant-numeric: tabular-nums; }
</style>
