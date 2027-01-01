<script lang="ts">
	import type { TreeNode } from '#lib/api/client.ts';
	import { formatRelative } from '#lib/format.ts';
	import { typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	import Reach from './Reach.svelte';
	/** brief lässt Typ und Zeitpunkt weg, für schmale Spalten. */
	let { nodes, brief = false }: { nodes: TreeNode[]; brief?: boolean } = $props();
</script>

<ul class={{ brief }}>
	{#each nodes as n (n.id)}
		{const type = $derived(workspace.typeById.get(n.typeId))}
		<li>
			<a href={nodeHref(n)}>
				{#if n.kind === 'folder'}<Icon name="folder" size={17} />{:else}<TypeIcon name={workspace.icon(n)} tile />{/if}
				<span class="title">{n.title}</span>
				{#if !brief}<span class="kind">{type ? typeName(type) : m.folder()}</span>{/if}
				<span class="status"><Led status={n.status} label={!brief && 'notable'} />{#if workspace.checks.get(n.id)}<Reach check={workspace.checks.get(n.id)!} short />{/if}</span>
				{#if !brief}<time datetime={n.updatedAt}>{formatRelative(n.updatedAt, getLocale())}</time>{/if}
			</a>
		</li>
	{/each}
</ul>

<style>
	li + li { border-top: 1px solid var(--line); }
	a { display: grid; grid-template-columns: 26px minmax(0, 1fr) 120px 110px 110px; align-items: center; gap: 12px; min-height: 40px; margin-inline: -8px; padding: 0 8px; border-radius: 6px; text-decoration: none; }
	.brief a { grid-template-columns: 26px minmax(0, 1fr) auto; min-height: 36px; }
	a:hover { background: var(--raised); }
	a > :global(svg) { justify-self: center; color: var(--muted); }
	.title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
	.status { display: flex; gap: 8px; }
	.kind, time { color: var(--muted); font-size: 13px; }
	time { text-align: right; }
	@container main (width < 640px) {
		a { grid-template-columns: 26px minmax(0, 1fr) auto; }
		.kind, time { display: none; }
	}
</style>
