<script lang="ts">
	import { api, type TreeNode } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';

	let { id }: { id: string } = $props();
	let result = $state.raw<{ nodes: TreeNode[]; hidden: number } | null>(null);
	let failed = $state(false);
	$effect(() => {
		api.backlinks(id).then((r) => (result = r), () => (failed = true));
	});
</script>

{#if failed || (result && (result.nodes.length || result.hidden))}
	<section>
		<h2>{m.backlinks()}</h2>
		{#if failed}<p class="muted">{m.backlinks_failed()}</p>{/if}
		<ul>
			{#each result?.nodes ?? [] as n (n.id)}
				<li><a href={nodeHref(n)}><TypeIcon name={workspace.icon(n)} />{n.title}</a></li>
			{/each}
		</ul>
		{#if result?.hidden}<p class="muted">{m.backlinks_hidden({ count: result.hidden })}</p>{/if}
	</section>
{/if}

<style>
	section { margin-top: 22px; }
	h2 { margin-bottom: 4px; }
	a { display: flex; align-items: center; gap: 8px; min-height: var(--row); border-bottom: 1px solid var(--line); text-decoration: none; overflow-wrap: anywhere; }
	a:hover { background: var(--raised); }
	a :global(svg) { color: var(--muted); }
	p { margin-top: 6px; }
</style>
