<script lang="ts">
	import { api, csvUrl, type Change, type ListedEntry, type Networks, type Rack, type ViewConfig } from '#lib/api/client.ts';
	import { untrack } from 'svelte';
	import { availableColumns, shownColumns, toggleColumn } from '#lib/columns.ts';
	import { columnLabel, errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { viewHref } from '#lib/views.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import BulkBar from './BulkBar.svelte';
	import EntryBoard from './EntryBoard.svelte';
	import EntryCards from './EntryCards.svelte';
	import EntryTable from './EntryTable.svelte';
	import EntryTree from './EntryTree.svelte';
	import Menu from './Menu.svelte';
	import NetworkView from './NetworkView.svelte';
	import NodeList from './NodeList.svelte';
	import RackView from './RackView.svelte';
	import Timeline from './Timeline.svelte';

	/** compact: Ausschnitt für die Übersicht, ohne Nachladen und Sortierköpfe. */
	let { config, compact = false, onsort, oncolumns }: { config: ViewConfig; compact?: boolean; onsort?: (by: string) => void; oncolumns?: (columns: string[]) => void } = $props();

	let items = $state.raw<ListedEntry[]>([]);
	let total = $state(0);
	let changes = $state.raw<Change[]>([]);
	let more = $state(false);
	let racks = $state.raw<Rack[]>([]);
	let networks = $state.raw<Networks | null>(null);
	/** Darstellung, zu der die geladenen Daten gehören. */
	let loaded = $state('');
	let loading = $state(true);
	let error = $state('');

	// Als Text verglichen, damit ein neues, aber gleiches Objekt nicht erneut lädt.
	// Die Spalten fehlen darin: Sie ändern nur die Darstellung, Auswahl und Zeilen sollen stehen bleiben.
	const key = $derived(JSON.stringify({ ...config, columns: undefined }));
	const limit = $derived(config.display === 'board' || config.display === 'tree' ? 500 : compact ? 8 : 100);
	const words = $derived(config.filter.text.toLowerCase().split(/\s+/).filter(Boolean));
	const named = <T extends { entry: { title: string } }>(list: T[]) => list.filter((x) => words.every((w) => x.entry.title.toLowerCase().includes(w)));
	const shownRacks = $derived(named(racks));
	const shownNetworks = $derived(networks && { ...networks, networks: named(networks.networks), other: words.length ? [] : networks.other });

	let selected = $state.raw<ReadonlySet<string>>(new Set());

	let request = 0;
	/** Nach Änderungen: dieselbe Menge neu laden, damit nachgeladene Zeilen stehen bleiben. */
	const reload = () => load(0, Math.min(500, Math.max(limit, items.length)));
	async function load(offset = 0, count = limit) {
		const mine = ++request;
		const { display, filter, sort, desc } = config;
		loading = true;
		try {
			let apply: () => void;
			if (display === 'rack') {
				const r = await api.racks();
				apply = () => (racks = r);
			} else if (display === 'network') {
				const n = await api.networks();
				apply = () => (networks = n);
			} else if (display === 'timeline') {
				const r = await api.changes({ ...filter, limit, offset });
				apply = () => {
					changes = offset ? [...changes, ...r.changes] : r.changes;
					more = r.more;
				};
			} else {
				const r = await api.entries({ ...filter, sort, desc, limit: count, offset });
				apply = () => {
					items = offset ? [...items, ...r.items] : r.items;
					total = r.total;
				};
			}
			if (mine !== request) return;
			apply();
			loaded = display;
			error = '';
		} catch (e) {
			if (mine === request) error = errorText(e);
		} finally {
			if (mine === request) loading = false;
		}
	}
	$effect(() => {
		void key;
		untrack(() => {
			selected = new Set();
			void load();
		});
	});
	$effect(() => {
		if (workspace.restored) untrack(() => void reload());
	});
	const separators = [['semicolon', m.csv_semicolon], ['comma', m.csv_comma], ['tab', m.csv_tab]] as const;
	const csv = (separator: string) => csvUrl({ ...config.filter, sort: config.sort, desc: config.desc, columns: config.columns?.join(','), separator, language: getLocale() });
	const type = $derived(workspace.typeById.get(config.filter.type));
	const columns = $derived(shownColumns(type, config, items));
	const asNodes = $derived(items.flatMap((e) => workspace.byId.get(e.id) ?? []));
	const filtered = $derived(Object.values(config.filter).some(Boolean));
</script>

{#if error}<div class="stack"><p class="alert" role="alert">{error}</p><p><button onclick={() => load()}>{m.retry()}</button></p></div>
{:else if loaded !== config.display}<p class="muted" role="status">{m.loading()} …</p>
{:else}
	<div class={{ stale: loading }} aria-busy={loading}>
		{#if config.display === 'rack'}
			{#if shownRacks.length}<RackView racks={shownRacks} all={racks} onchanged={compact ? undefined : () => load()} />{:else}<p class="muted">{racks.length ? m.filter_none() : m.rack_empty()}</p>{/if}
		{:else if config.display === 'network'}
			{#if shownNetworks && (shownNetworks.networks.length || shownNetworks.other.length)}<NetworkView data={shownNetworks} onchanged={compact ? undefined : () => load()} />{:else}<p class="muted">{networks?.networks.length ? m.filter_none() : m.network_empty()}</p>{/if}
		{:else if config.display === 'timeline'}
			{#if changes.length}<Timeline {changes} />{:else}<p class="muted">{filtered ? m.filter_none() : m.timeline_empty()}</p>{/if}
			{#if more && !compact}<p class="more"><button onclick={() => load(changes.length)} disabled={loading}>{m.load_more()}</button></p>{/if}
		{:else if !items.length}
			<p class="muted">{filtered ? m.filter_none() : m.tree_empty()}</p>
		{:else}
			{#if !compact}
				<div class="count">
					<p class="muted" role="status">{m.entries_total({ count: total })}</p>
					{#if config.display === 'table'}
						<div class="tools">
							{#if oncolumns}
								<Menu label={m.columns_choose()} tall>
									{#snippet trigger()}{m.columns()}{/snippet}
									{#each availableColumns(type) as c (c.key)}
										<li><label class="column"><input type="checkbox" aria-label={m.column_named({ name: columnLabel(type, c) })} checked={columns.some((x) => x.key === c.key)} onchange={() => oncolumns(toggleColumn(columns, c.key))} />{columnLabel(type, c)}</label></li>
									{/each}
									{#if config.columns?.length}<li class="line"><button onclick={() => oncolumns([])}>{m.columns_reset()}</button></li>{/if}
								</Menu>
							{/if}
							<Menu label={m.csv_export()}>
								{#snippet trigger()}{m.csv()}{/snippet}
								<li class="hint">{m.csv_text()}</li>
								{#each separators as [id, text] (id)}<li><a href={csv(id)} download>{text()}</a></li>{/each}
							</Menu>
						</div>
					{/if}
				</div>
			{/if}
			{#if config.display === 'tree'}<EntryTree {items} />
			{:else if config.display === 'list'}<NodeList nodes={asNodes} />
			{:else if config.display === 'cards'}<EntryCards {items} />
			{:else if config.display === 'board'}<EntryBoard bind:items only={config.filter.status} />
			{:else}<EntryTable {items} {config} {columns} {onsort} onchanged={compact ? undefined : reload} bind:selected />{#if !compact}<BulkBar {items} bind:selected onchanged={reload} />{/if}{/if}
			{#if items.length < total && compact}<p class="more"><a href={viewHref(config)}>{m.show_all({ count: total })}</a></p>
			{:else if items.length < total}
				{#if limit === 500}<p class="muted more">{m.board_limited({ shown: items.length, total })}</p>{/if}
				<p class="more"><button onclick={() => load(items.length)} disabled={loading}>{m.load_more()}</button></p>
			{/if}
		{/if}
	</div>
{/if}

<style>
	.stale { opacity: 0.6; }
	.count { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 34px; margin-bottom: 6px; }
	.count a { white-space: nowrap; }
	.tools { display: flex; gap: 6px; }
	.column { display: flex; align-items: center; gap: 9px; min-height: 34px; margin: 0; padding: 0 10px; color: var(--text); font-size: 14px; font-weight: 450; }
	.hint { padding: 6px 10px; color: var(--muted); font-size: 12.5px; }
	.more { margin-top: 12px; }
</style>
