<script lang="ts">
	import { page } from '$app/state';
	import Breadcrumb from '#lib/components/Breadcrumb.svelte';
	import MarkButtons from '#lib/components/MarkButtons.svelte';
	import NodeList from '#lib/components/NodeList.svelte';
	import NodeMenu from '#lib/components/NodeMenu.svelte';
	import NotFound from '#lib/components/NotFound.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	const folder = $derived(workspace.byId.get(page.params.id ?? ''));
	const nodes = $derived(workspace.children.get(page.params.id ?? '') ?? []);
</script>

<svelte:head><title>{folder?.title ?? m.not_found_title()} – Racklore</title></svelte:head>

{#if folder?.kind === 'folder'}
	<div class="page">
		<Breadcrumb id={folder.id} />
		<div class="head">
			<h1>{folder.title}</h1>
			<div class="actions"><NodeMenu node={folder} />{#key folder.id}<MarkButtons id={folder.id} />{/key}</div>
		</div>
		{#if nodes.length}<NodeList {nodes} />{:else}<p class="muted">{m.folder_empty()}</p>{/if}
	</div>
{:else}
	<NotFound />
{/if}

<style>
	.page { padding: 16px 24px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 16px; }
	h1 { font-size: 20px; overflow-wrap: anywhere; }
</style>
