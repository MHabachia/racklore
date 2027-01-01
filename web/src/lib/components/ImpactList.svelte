<script lang="ts">
	import type { Impact } from '#lib/api/client.ts';
	import { relationLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	let { title, impact, onclose }: { title: string; impact: Impact | null; onclose: () => void } = $props();
	const effects = ['outage', 'unreachable', 'disconnected', 'unclear', 'backup'] as const;
	const label = { outage: m.impact_outage, unreachable: m.impact_unreachable, disconnected: m.impact_disconnected, unclear: m.impact_unclear, backup: m.impact_backup };
	const name = (id: string) => workspace.byId.get(id)?.title ?? impact?.steps.find((x) => x.entry.id === id)?.entry.title ?? '';
</script>

<section class="impact">
	<h2>{title}</h2>
	{#if !impact}<p class="muted" role="status">{m.loading()} …</p>
	{:else}
		{#if impact.steps.length}<p class="muted">{m.impact_note()}</p>{:else}<p>{m.impact_none()}</p>{/if}
		{#each effects as effect (effect)}
			{const steps = $derived(impact.steps.filter((s) => s.effect === effect))}
			{#if steps.length}
				<h3 class={effect}>{label[effect]()} ({steps.length})</h3>
				{#if effect === 'unclear'}<p class="muted">{m.impact_unclear_text()}</p>{/if}
				<ul>
					{#each steps as s (s.entry.id)}
						<li><a href={nodeHref(s.entry)}>{s.entry.title}</a>{#if s.type}<small class="muted">{relationLabel(s.type)} {name(s.via)}</small>{/if}</li>
					{/each}
				</ul>
			{/if}
		{/each}
		{#if impact.hidden}<p class="muted">{m.impact_hidden({ count: impact.hidden })}</p>{/if}
		{#if !impact.cabled}<p class="muted">{m.impact_uncabled()}</p>
		{:else if impact.unplaced}<p class="muted">{m.impact_unplaced({ count: impact.unplaced })}</p>{/if}
	{/if}
	<p><button onclick={onclose}>{m.impact_close()}</button></p>
</section>

<style>
	h2 { overflow-wrap: anywhere; }
	h3 { margin: 12px 0 2px; font-size: 13px; }
	.outage { color: var(--bad); } .unreachable, .disconnected { color: var(--warn); } .backup { color: var(--info); } .unclear { color: var(--text); }
	li { padding: 4px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	small { display: block; }
	p { margin-top: 8px; }
	h3 + p { margin-top: 0; font-size: 12.5px; }
</style>
