<script lang="ts">
	import { goto } from '$app/navigation';
	import { tick } from 'svelte';
	import { api, type TreeNode } from '#lib/api/client.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { ancestors, visibleRows, type Row } from '#lib/tree.ts';
	import { undoMove } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	import Reach from './Reach.svelte';

	let { selected, onnavigate }: { selected: string; onnavigate?: () => void } = $props();

	type Zone = 'before' | 'inside' | 'after';
	let focused = $state('');
	let dragged = $state('');
	let drop = $state.raw<{ id: string; zone: Zone } | null>(null);
	let list = $state<HTMLElement>();

	const rows = $derived(visibleRows(workspace.children, workspace.expanded));
	// Genau eine Zeile ist per Tab erreichbar, innerhalb des Baums führen die Pfeiltasten.
	const tabStop = $derived(
		rows.find((r) => r.node.id === focused)?.node.id ?? rows.find((r) => r.node.id === selected)?.node.id ?? rows[0]?.node.id
	);

	async function focusRow(row: Row | undefined) {
		if (!row) return;
		focused = row.node.id;
		await tick();
		list?.querySelector<HTMLElement>(`[data-id="${CSS.escape(row.node.id)}"]`)?.focus();
	}

	function open(node: TreeNode) {
		void goto(nodeHref(node));
		onnavigate?.();
	}

	function keydown(event: KeyboardEvent, row: Row, i: number) {
		if (event.ctrlKey || event.metaKey || event.altKey) return;
		const id = row.node.id;
		switch (event.key) {
			case 'ArrowDown': void focusRow(rows[i + 1]); break;
			case 'ArrowUp': void focusRow(rows[i - 1]); break;
			case 'Home': void focusRow(rows[0]); break;
			case 'End': void focusRow(rows.at(-1)); break;
			case 'ArrowRight':
				if (row.hasChildren && !row.expanded) workspace.setExpanded(id, true);
				else if (row.expanded) void focusRow(rows[i + 1]);
				break;
			case 'ArrowLeft':
				if (row.expanded) workspace.setExpanded(id, false);
				else void focusRow(rows.find((r) => r.node.id === row.node.parentId));
				break;
			case 'Enter': case ' ': open(row.node); break;
			default: return;
		}
		event.preventDefault();
	}

	function zoneAt(event: DragEvent, node: TreeNode): Zone {
		const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
		const y = (event.clientY - box.top) / box.height;
		if (node.kind === 'folder') return y < 0.25 ? 'before' : y > 0.75 ? 'after' : 'inside';
		return y < 0.5 ? 'before' : 'after';
	}

	function allowed(node: TreeNode, zone: Zone): boolean {
		if (!dragged || node.id === dragged) return false;
		if (ancestors(workspace.byId, node.id).some((a) => a.id === dragged)) return false;
		const target = zone === 'inside' ? node : workspace.byId.get(node.parentId);
		return target ? target.canEdit : workspace.canEditRoot;
	}

	function dragstart(event: DragEvent, node: TreeNode) {
		dragged = node.id;
		if (!event.dataTransfer) return;
		event.dataTransfer.effectAllowed = 'move';
		event.dataTransfer.setData('text/plain', node.title); // Firefox zieht nur mit Daten
	}

	function dragover(event: DragEvent, node: TreeNode) {
		const zone = zoneAt(event, node);
		if (!allowed(node, zone)) {
			drop = null;
			return;
		}
		event.preventDefault();
		if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
		drop = { id: node.id, zone };
	}

	async function dropped(event: DragEvent, node: TreeNode) {
		event.preventDefault();
		const zone = zoneAt(event, node);
		const id = dragged;
		const ok = allowed(node, zone);
		dragged = '';
		drop = null;
		if (!ok) return;
		const parentId = zone === 'inside' ? node.id : node.parentId;
		const siblings = (workspace.children.get(parentId) ?? []).filter((n) => n.id !== id);
		const at = siblings.findIndex((n) => n.id === node.id);
		const before = zone === 'before' ? node.id : zone === 'after' ? (siblings[at + 1]?.id ?? '') : '';
		try {
			const steps = undoMove(api, workspace.children, [id], parentId);
			await api.move(id, parentId, before);
			await workspace.refreshTree();
			workspace.reveal(id);
			workspace.offerUndo(m.moved({ target: workspace.byId.get(parentId)?.title ?? m.top_level() }), steps);
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

{#if rows.length === 0}
	<p class="empty muted">{m.tree_empty()}</p>
{:else}
	<div class="tree" role="tree" aria-label={m.tree_label()} bind:this={list}>
		{#each rows as row, i (row.node.id)}
			{const n = $derived(row.node)}
			<div role="treeitem" tabindex={n.id === tabStop ? 0 : -1} data-id={n.id}
				aria-level={row.level} aria-posinset={row.index + 1} aria-setsize={row.siblings}
				aria-expanded={row.hasChildren ? row.expanded : undefined} aria-selected={n.id === selected}
				class={['row', drop?.id === n.id && drop.zone, { selected: n.id === selected, dragged: n.id === dragged }]}
				style:--level={row.level - 1} draggable={n.canEdit}
				onclick={() => { focused = n.id; open(n); }}
				onkeydown={(e) => keydown(e, row, i)}
				onfocus={() => (focused = n.id)}
				ondragstart={(e) => dragstart(e, n)}
				ondragenter={(e) => dragover(e, n)}
				ondragend={() => { dragged = ''; drop = null; }}
				ondragover={(e) => dragover(e, n)}
				ondragleave={() => { if (drop?.id === n.id) drop = null; }}
				ondrop={(e) => dropped(e, n)}>
				<!-- Mausweg zum Auf- und Zuklappen; die Tastatur nutzt Pfeil rechts und links. -->
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<span class={['twist', { open: row.expanded }]} aria-hidden="true"
					onclick={(e) => { if (row.hasChildren) { e.stopPropagation(); workspace.setExpanded(n.id, !row.expanded); } }}>
					{#if row.hasChildren}<Icon name="chevron" size={12} />{/if}
				</span>
				{#if n.kind === 'folder'}<Icon name="folder" size={17} />{:else}<TypeIcon name={workspace.icon(n)} size={17} />{/if}
				<span class="title">{n.title}</span>
				{const check = $derived(workspace.checks.get(n.id))}
				{#if check}<Reach {check} short />{/if}
				<Led status={n.status} />
			</div>
		{/each}
	</div>
{/if}

<style>
	.tree { padding: 4px 0 24px; }
	.row {
		position: relative;
		display: flex;
		align-items: center;
		gap: 7px;
		height: var(--row);
		margin: 0 10px;
		padding: 0 10px 0 calc(var(--level) * 16px);
		border-radius: 6px;
		cursor: pointer;
		user-select: none;
	}
	.row > :global(svg) { color: var(--muted); }
	.row:hover { background: color-mix(in srgb, var(--select) 55%, transparent); }
	.row:focus-visible { outline-offset: -2px; }
	.row.selected { background: var(--select); font-weight: 550; }
	.row.selected > :global(svg) { color: var(--accent); }
	.dragged { opacity: 0.45; }
	.inside { outline: 2px solid var(--accent); outline-offset: -2px; }
	.before::before, .after::after { content: ''; position: absolute; left: calc(18px + var(--level) * 16px); right: 0; height: 2px; background: var(--accent); }
	.before::before { top: -1px; }
	.after::after { bottom: -1px; }
	.twist { display: inline-flex; flex: none; align-items: center; justify-content: center; width: 18px; height: 100%; color: var(--muted); transition: rotate 0.12s; }
	.twist.open { rotate: 90deg; }
	.title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.empty { padding: 12px 16px; }
</style>
