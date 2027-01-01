<script lang="ts">
	import type { ListedEntry, TreeNode } from '#lib/api/client.ts';
	import { ancestors, childrenByParent } from '#lib/tree.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';

	/** Zeigt die Treffer in ihren Ordnern; Reihenfolge wie im Seitenbaum. */
	let { items }: { items: ListedEntry[] } = $props();
	const children = $derived.by(() => {
		const keep = new Set<string>();
		for (const e of items) {
			keep.add(e.id);
			for (const a of ancestors(workspace.byId, e.id)) keep.add(a.id);
		}
		return childrenByParent(workspace.nodes.filter((n) => keep.has(n.id)));
	});
</script>

{#snippet level(nodes: TreeNode[])}
	<ul>
		{#each nodes as n (n.id)}
			{const inner = $derived(children.get(n.id))}
			<li>
				{#if inner}<details open><summary>{@render row(n)}</summary>{@render level(inner)}</details>{:else}<div class="leaf">{@render row(n)}</div>{/if}
			</li>
		{/each}
	</ul>
{/snippet}
{#snippet row(n: TreeNode)}{#if n.kind === 'folder'}<Icon name="folder" size={17} />{:else}<TypeIcon name={workspace.icon(n)} size={17} />{/if}<a href={nodeHref(n)}>{n.title}</a><Led status={n.status} />{/snippet}

{@render level(children.get('') ?? [])}

<style>
	ul ul { margin-left: 7px; padding-left: 14px; border-left: 1px solid var(--line); }
	summary, .leaf { display: flex; align-items: center; gap: 8px; min-height: var(--row); }
	summary { cursor: pointer; }
	summary::before { content: '▸'; width: 10px; color: var(--muted); }
	details[open] > summary::before { content: '▾'; }
	.leaf { padding-left: 18px; }
	summary :global(svg), .leaf :global(svg) { flex: none; }
	a { overflow-wrap: anywhere; text-decoration: none; }
	a:hover { text-decoration: underline; }
</style>
