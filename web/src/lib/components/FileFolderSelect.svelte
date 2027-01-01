<script lang="ts">
	import type { FileFolder } from '#lib/api/client.ts';
	import { flattenFolders } from '#lib/files.ts';
	import { m } from '#lib/paraglide/messages.js';
	let { id, folders, value = $bindable(), exclude = '' }: { id: string; folders: FileFolder[]; value: string; exclude?: string } = $props();
</script>

<select {id} bind:value>
	<option value="">{m.top_level()}</option>
	{#each flattenFolders(folders, exclude) as f (f.id)}<option value={f.id}>{'\u2003'.repeat(f.level + 1)}{f.title}</option>{/each}
</select>
