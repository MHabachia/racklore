<script lang="ts">
	import { onMount } from 'svelte';
	import { api, archiveUrl, exportUrl, type TreeNode } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import AclDialog from './AclDialog.svelte';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import NodeDialogs, { type Action } from './NodeDialogs.svelte';
	import ShareDialog from './ShareDialog.svelte';

	let { node }: { node: TreeNode } = $props();
	let action = $state.raw<Action | null>(null);
	let dialog = $state<'rights' | 'share' | null>(null);
	let pdf = $state(false);
	const entry = $derived(node.kind === 'entry');
	const canCreate = $derived(workspace.canEditRoot || workspace.nodes.some((n) => n.kind === 'folder' && n.canEdit));

	onMount(async () => {
		if (!entry) return;
		try {
			pdf = (await api.features()).pdf;
		} catch (e) {
			console.error(e); // dann fehlt nur ein Menüpunkt, die Druckansicht bleibt
		}
	});

</script>


<Menu label={m.more()}>
	{#snippet trigger()}<Icon name="more" />{/snippet}
	{#snippet children()}
		{#if node.canEdit}
			{#if !entry}<li><button onclick={() => (action = { kind: 'rename', node })}>{m.rename()}</button></li>{/if}
			<li><button onclick={() => (action = { kind: 'move', node })}>{m.move()}</button></li>
		{/if}
		{#if entry && canCreate}<li><button onclick={() => (action = { kind: 'duplicate', node })}>{m.duplicate()}</button></li>{/if}
		{#if node.canManage}
			<li><button onclick={() => (dialog = 'rights')}>{m.rights()}</button></li>
			{#if entry}<li><button onclick={() => (dialog = 'share')}>{m.share()}</button></li>{/if}
		{/if}
		{#if entry}
			<li class="line"><a href="/print/{node.id}" target="_blank">{m.print_view()}</a></li>
			{#if pdf}<li><a href={exportUrl(node.id, 'pdf')} download>{m.export_as({ format: 'PDF' })}</a></li>{/if}
			<li><a href={exportUrl(node.id, 'html')} download>{m.export_as({ format: 'HTML' })}</a></li>
			<li><a href={exportUrl(node.id, 'markdown')} download>{m.export_as({ format: 'Markdown' })}</a></li>
		{:else}
			<li class="line"><a href={archiveUrl(node.id, 'markdown')} download>{m.export_as({ format: 'Markdown (ZIP)' })}</a></li>
			<li><a href={archiveUrl(node.id, 'html')} download>{m.export_as({ format: 'HTML (ZIP)' })}</a></li>
		{/if}
		{#if node.canEdit}<li class="line"><button class="bad" onclick={() => (action = { kind: 'delete', node })}>{m.delete()}</button></li>{/if}
	{/snippet}
</Menu>

{#if action}{#key action}<NodeDialogs {action} onclose={() => (action = null)} />{/key}{/if}
{#if dialog === 'rights'}<AclDialog id={node.id} title={node.title} onclose={() => (dialog = null)} />{/if}
{#if dialog === 'share'}<ShareDialog id={node.id} title={node.title} onclose={() => (dialog = null)} />{/if}
