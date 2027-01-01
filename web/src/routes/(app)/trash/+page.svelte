<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Trash } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { formatFileSize, formatRelative } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	type Item = { kind: 'nodes' | 'files'; id: string; title: string; icon: string; note: string; canPurge: boolean };
	let trash = $state.raw<Trash | null>(null);
	let error = $state('');
	let purging = $state.raw<Item | null>(null);

	const nodes = $derived(
		(trash?.nodes ?? []).map((n): Item => ({
			kind: 'nodes', id: n.id, title: n.title, canPurge: n.canPurge,
			icon: n.kind === 'folder' ? 'folder' : workspace.icon(n),
			note: [n.count > 1 ? m.trash_count({ count: n.count }) : '', formatRelative(n.deletedAt, getLocale()), n.deletedBy].filter(Boolean).join(', ')
		}))
	);
	const files = $derived(
		(trash?.files ?? []).map((f): Item => ({
			kind: 'files', id: f.id, title: f.name, canPurge: f.canPurge, icon: 'file',
			note: `${formatFileSize(f.size, getLocale())}, ${formatRelative(f.deletedAt, getLocale())}`
		}))
	);

	async function load() {
		error = '';
		try {
			trash = await api.trash();
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	async function restore(i: Item) {
		error = '';
		try {
			await api.undelete(i.kind, i.id);
			workspace.notice = m.restored();
			await Promise.all([load(), workspace.refreshTree()]);
		} catch (e) {
			error = errorText(e);
		}
	}
</script>

<svelte:head><title>{m.trash()} – Racklore</title></svelte:head>

{#snippet list(title: string, items: Item[])}
	{#if items.length}
		<section class="card">
			<h2>{title}</h2>
			<ul>
				{#each items as i (i.id)}
					<li>
						<Icon name={i.icon} /><span class="title">{i.title}</span><span class="muted">{i.note}</span>
						<span class="actions">
							<button onclick={() => restore(i)}>{m.trash_restore()}</button>
							{#if i.canPurge}<button class="danger" onclick={() => (purging = i)}>{m.trash_purge()}</button>{/if}
						</span>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
{/snippet}

<div class="page">
	<h1>{m.trash()}</h1>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	{#if trash}
		{@render list(m.trash_nodes(), nodes)}
		{@render list(m.files(), files)}
		{#if !nodes.length && !files.length}<p class="muted">{m.trash_empty()}</p>{/if}
	{:else if !error}<p class="muted" role="status">{m.loading()} …</p>{/if}
</div>

{#if purging}
	{const current = $derived(purging)}
	<Dialog title={m.trash_purge_title({ title: current.title })} submit={m.trash_purge()} danger onclose={() => (purging = null)}
		onsubmit={async () => { await api.purge(current.kind, current.id); await load(); }}>
		{#snippet children()}<p>{current.kind === 'nodes' ? m.trash_purge_node() : m.trash_purge_file()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 14px; }
	section { margin-bottom: 18px; }
	ul { margin-top: 6px; }
	li { display: grid; grid-template-columns: 16px minmax(0, 1fr) auto auto; align-items: center; gap: 12px; min-height: 42px; padding: 5px 4px; }
	li + li { border-top: 1px solid var(--line); }
	li > :global(svg) { color: var(--muted); }
	.title { font-weight: 500; overflow-wrap: anywhere; }
	@container main (width < 700px) { li { grid-template-columns: 16px minmax(0, 1fr); } li > .muted, li > .actions { grid-column: 2; } }
</style>
