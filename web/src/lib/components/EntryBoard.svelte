<script lang="ts">
	import { api, type ListedEntry } from '#lib/api/client.ts';
	import { errorText, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { undoStatus } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';

	let { items = $bindable(), only = '' }: { items: ListedEntry[]; only?: string } = $props();
	const all = ['', 'planned', 'active', 'maintenance', 'offline', 'retired'];
	const statuses = $derived(only ? [only] : all);
	let dragged = $state('');
	let over = $state<string | null>(null);

	async function move(id: string, status: string) {
		const entry = items.find((e) => e.id === id);
		if (!entry?.canEdit || entry.status === status) return;
		const put = (value: string) => (items = items.map((e) => (e.id === id ? { ...e, status: value } : e)));
		put(status);
		try {
			await api.setStatus(id, status);
			workspace.offerUndo(m.status_changed({ title: entry.title, status: statusLabel(status) }), [undoStatus(api, entry, entry.status, status)]);
			await workspace.refreshTree();
		} catch (e) {
			put(entry.status);
			workspace.notice = errorText(e);
		}
	}
	function drop(event: DragEvent, status: string) {
		event.preventDefault();
		over = null;
		void move(dragged, status);
	}
</script>

<div class="board">
	{#each statuses as s (s)}
		{const cards = $derived(items.filter((e) => e.status === s))}
		<section aria-label={statusLabel(s)} class={{ over: over === s && dragged }}
			ondragover={(e) => { if (dragged) { e.preventDefault(); over = s; } }} ondragleave={() => (over = null)} ondrop={(e) => drop(e, s)}>
			<h3>{#if s}<Led status={s} label />{:else}{statusLabel(s)}{/if}<span class="muted">{cards.length}</span></h3>
			<ul>
				{#each cards as e (e.id)}
					{const type = $derived(workspace.typeById.get(e.typeId))}
					<li draggable={e.canEdit} ondragstart={(ev) => { dragged = e.id; ev.dataTransfer!.effectAllowed = 'move'; ev.dataTransfer!.setData('text/plain', e.title); }} ondragend={() => { dragged = ''; over = null; }}>
						<a href={nodeHref(e)} draggable="false">{e.title}</a>
						<span class="muted"><TypeIcon name={workspace.icon(e)} />{type ? typeName(type) : ''}</span>
						{#if e.addresses.length}<span class="mono">{e.addresses[0]}</span>{/if}
						{#if e.canEdit}
							<select aria-label={m.board_move({ title: e.title })} value={e.status} onchange={(ev) => move(e.id, ev.currentTarget.value)}>
								{#each all as o (o)}<option value={o}>{statusLabel(o)}</option>{/each}
							</select>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
	{/each}
</div>

<style>
	.board { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(190px, 1fr); gap: 10px; overflow-x: auto; }
	section { min-height: 160px; padding: 8px; border: 1px solid var(--line); border-radius: var(--radius); }
	section.over { border-color: var(--accent); background: var(--panel); }
	h3 { display: flex; justify-content: space-between; margin-bottom: 8px; font-size: 13px; }
	ul { display: grid; gap: 6px; }
	li { display: grid; gap: 3px; min-width: 0; padding: 7px 9px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow-wrap: anywhere; }
	li[draggable='true'] { cursor: grab; }
	li a { font-weight: 500; text-decoration: none; }
	li a:hover { text-decoration: underline; }
	li .muted { display: flex; align-items: center; gap: 6px; font-size: 12.5px; }
	select { min-height: 26px; padding: 0 4px; border-color: var(--line); font-size: 12.5px; }
</style>
