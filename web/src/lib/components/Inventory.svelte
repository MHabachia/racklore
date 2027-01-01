<script lang="ts">
	// Wie die Front eines Racks: je Eintrag eine Leuchte, Auffälliges zuerst.
	import type { EntryType, TreeNode } from '#lib/api/client.ts';
	import { categoryLabel, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	let { entries }: { entries: TreeNode[] } = $props();

	const SHOWN = 7;
	const order = ['offline', 'maintenance', 'planned', 'active', 'retired', ''];
	const byType = $derived(Map.groupBy(entries, (n) => n.typeId));
	const groups = $derived(
		(['infra', 'custom', 'doc'] as const)
			.map((category) => ({ category, types: workspace.types.filter((t) => t.category === category && byType.has(t.id)) }))
			.filter((g) => g.types.length)
	);
	const lights = (t: EntryType) => byType.get(t.id)!.map((n) => n.status).sort((a, b) => order.indexOf(a) - order.indexOf(b));
	const summary = (list: string[]) => [...Map.groupBy(list, (s) => s)].filter(([s]) => s).map(([s, all]) => `${statusLabel(s)}: ${all.length}`).join(', ');
</script>

<section class="card">
	<h2>{m.inventory()}</h2>
	{#each groups as g (g.category)}
		<h3>{categoryLabel(g.category)}</h3>
		<ul>
			{#each g.types as t (t.id)}
				{const list = $derived(lights(t))}
				<li><a href="/views?as=table&type={encodeURIComponent(t.id)}" title={summary(list)}>
					<TypeIcon name={t.icon} tile /><span class="type">{typeName(t)}</span>
					{#if g.category !== 'doc'}
						<span class="lights" aria-hidden="true">{#each list.slice(0, SHOWN) as s, i (i)}{#if s}<Led status={s} />{/if}{/each}{#if list.length > SHOWN}<small class="muted">+{list.length - SHOWN}</small>{/if}</span>
						<span class="visually-hidden">{summary(list)}</span>
					{/if}
					<strong>{list.length}</strong></a></li>
			{/each}
		</ul>
	{/each}
</section>

<style>
	h3 { margin: 14px 0 4px; color: var(--muted); font-size: 13px; font-weight: 400; }
	h2 + h3 { margin-top: 0; }
	a { display: grid; grid-template-columns: 26px minmax(0, 1fr) auto minmax(18px, auto); align-items: center; gap: 10px; min-height: 36px; margin-inline: -8px; padding: 4px 8px; border-radius: 6px; text-decoration: none; }
	a:hover { background: var(--raised); }
	.type { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lights { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; }
	strong { grid-column: 4; text-align: right; font-weight: 600; font-variant-numeric: tabular-nums; }
</style>
