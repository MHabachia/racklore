<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { ancestors } from '#lib/tree.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	let { id }: { id: string } = $props();
	const path = $derived(ancestors(workspace.byId, id));
</script>

<nav aria-label={m.location()}>
	<ol>
		<li><a href="/">{m.overview()}</a></li>
		{#each path as n (n.id)}<li><a href={nodeHref(n)}>{n.title}</a></li>{/each}
	</ol>
</nav>

<style>
	ol { display: flex; flex-wrap: wrap; margin: 0 0 8px; padding: 0; list-style: none; color: var(--muted); font-size: 13px; }
	li:not(:first-child)::before { content: '/'; margin: 0 7px; }
	a { text-decoration: none; }
	a:hover { color: var(--text); text-decoration: underline; }
</style>
