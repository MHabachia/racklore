<script lang="ts">
	import { api, type FileInfo } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { uploads } from '#lib/uploads.svelte.ts';
	import DropZone from './DropZone.svelte';
	import FileList from './FileList.svelte';
	import Icon from './Icon.svelte';

	let { id, canEdit, count = $bindable(0) }: { id: string; canEdit: boolean; count?: number } = $props();
	let files = $state.raw<FileInfo[]>([]);
	let more = $state(false);
	let loaded = $state(false);
	let failed = $state(false);

	async function load(offset = 0) {
		try {
			const r = await api.files({ entry: id, offset });
			files = offset ? [...files, ...r.files] : r.files;
			count = files.length;
			more = r.more;
			failed = false;
			loaded = true;
		} catch (e) {
			console.error(e);
			failed = true;
		}
	}
	$effect(() => {
		void uploads.finished;
		void load();
	});
</script>

{#if canEdit || files.length || failed}
	<section>
		<DropZone enabled={canEdit} onfiles={(f) => void uploads.add(f, { entry: id })}>
			{#snippet children(pick)}
				<div class="head">
					<h2>{m.attachments()}</h2>
					{#if canEdit}<button type="button" onclick={pick}><Icon name="upload" />{m.upload()}</button>{/if}
				</div>
				{#if failed}<p class="muted">{m.attachments_failed()}</p>{/if}
				{#if files.length}<FileList {files} compact />{:else if loaded}<p class="muted">{m.files_empty()}</p>{/if}
				{#if more}<button type="button" class="quiet" onclick={() => load(files.length)}>{m.search_more()}</button>{/if}
			{/snippet}
		</DropZone>
	</section>
{:else}
	<p class="muted">{m.files_empty_read()}</p>
{/if}

<style>
	section { margin-top: 0; }
	.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 4px; }
</style>
