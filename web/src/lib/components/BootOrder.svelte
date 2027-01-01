<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type BootOrder } from '#lib/api/client.ts';
	import { errorText, stageLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';

	/** Bereits geladene Reihenfolge; ohne sie lädt der Baustein selbst. */
	let { given = null }: { given?: BootOrder | null } = $props();
	let loaded = $state.raw<BootOrder | null>(null);
	const order = $derived(given ?? loaded);
	let error = $state('');
	const names = $derived(new Map(order?.steps.flatMap((s) => s.items.map((i) => [i.entry.id, i.entry.title] as const))));
	const waits = (ids: string[]) => ids.map((id) => names.get(id) ?? workspace.byId.get(id)?.title ?? '').filter(Boolean).join(', ');

	async function load() {
		error = '';
		try {
			loaded = await api.bootOrder();
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(() => void (given ?? load()));
</script>

{#if error}<div class="alert stack" role="alert"><p>{error}</p><div><button onclick={load}>{m.retry()}</button></div></div>
{:else if !order}<p class="muted" role="status">{m.loading()} …</p>
{:else if !order.steps.length}<p class="muted">{m.boot_empty()}</p>
{:else}
	{#if order.incomplete}<p class="muted before">{m.boot_incomplete()}</p>{/if}
	<ol>
		{#each order.steps as step, i (i)}
			<li class={{ circular: step.circular }}>
				<span class="number" aria-hidden="true">{i + 1}</span>
				<div>
					<h2>{order.steps[i - 1]?.stage === step.stage ? m.boot_then({ stage: stageLabel(step.stage) }) : stageLabel(step.stage)}</h2>
					{#if step.circular}<p class="loop">{m.boot_circular()}</p>{/if}
					<ul>
						{#each step.items as item (item.entry.id)}
							<li><a href={nodeHref(item.entry)}><TypeIcon name={workspace.icon(item.entry)} /><span>{item.entry.title}</span></a>{#if item.waitsFor.length}<small class="muted">{m.boot_waits({ names: waits(item.waitsFor) })}</small>{/if}</li>
						{/each}
					</ul>
				</div>
			</li>
		{/each}
	</ol>
{/if}

<style>
	ol { max-width: 760px; margin: 0; padding: 0; list-style: none; }
	ol > li { position: relative; display: grid; grid-template-columns: 34px minmax(0, 1fr); gap: 14px; padding-bottom: 24px; break-inside: avoid; }
	ol > li:not(:last-child)::before { content: ''; position: absolute; top: 36px; bottom: 2px; left: 16px; border-left: 2px solid var(--line); }
	.number { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 10px; background: var(--raised); font-weight: 600; font-variant-numeric: tabular-nums; }
	.circular .number { background: color-mix(in srgb, var(--warn) 18%, transparent); color: var(--warn); }
	.loop { color: var(--warn); }
	h2 { min-height: 34px; display: flex; align-items: center; }
	ul li { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 14px; padding: 5px 0; border-bottom: 1px solid var(--line); }
	a { display: inline-flex; align-items: center; gap: 8px; font-weight: 500; text-decoration: none; overflow-wrap: anywhere; }
	a:hover span { text-decoration: underline; }
	small { overflow-wrap: anywhere; }
	.before { margin-bottom: 14px; }
</style>
