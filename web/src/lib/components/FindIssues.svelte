<script lang="ts">
	import type { FindIssue } from '#lib/api/client.ts';
	import { foundIssue } from '#lib/messages.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	let { issues }: { issues: FindIssue[] } = $props();
</script>

<ul>
	{#each issues as i, n (n)}
		<li>
			<strong>{foundIssue(i.code, i.value)}</strong>
			<span class="muted">{i.items.join(', ')}{#each i.entries as e, k (e.id)}{k || i.items.length ? ', ' : ''}<a href={nodeHref(workspace.byId.get(e.id) ?? { id: e.id, slug: '' })}>{e.title}</a>{/each}</span>
		</li>
	{/each}
</ul>

<style>
	li { display: grid; gap: 2px; padding: 7px 0; overflow-wrap: anywhere; }
	li + li { border-top: 1px solid var(--line); }
	strong { font-weight: 500; }
</style>
