<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { folderOptions } from '#lib/tree.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	let { id, value = $bindable(), exclude = '' }: { id: string; value: string; exclude?: string } = $props();
	const options = $derived(folderOptions(workspace.children, exclude));
</script>

<select {id} bind:value>
	{#if workspace.canEditRoot}<option value="">{m.top_level()}</option>{/if}
	{#each options as o (o.id)}
		<option value={o.id}>{'\u2003'.repeat(o.level + 1)}{o.title}</option>
	{/each}
</select>
