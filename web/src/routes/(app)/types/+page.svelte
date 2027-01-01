<script lang="ts">
	import type { EntryType } from '#lib/api/client.ts';
	import { api } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import TypeIcon from '#lib/components/TypeIcon.svelte';
	import TypeEditor from '#lib/components/TypeEditor.svelte';
	import { fieldLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	let editing = $state.raw<EntryType | 'new' | null>(null);
	let deleting = $state.raw<EntryType | null>(null);
	const builtin = $derived(workspace.types.filter((t) => t.builtin));
	const custom = $derived(workspace.types.filter((t) => !t.builtin));
</script>

<svelte:head><title>{m.types()} – Racklore</title></svelte:head>

{#snippet row(t: EntryType)}
	<li>
		<TypeIcon name={t.icon} tile />
		<span class="name">{typeName(t)}</span>
		<span class="muted">{t.fields.map((f) => fieldLabel(t, f)).join(', ')}</span>
		{#if !t.builtin && workspace.user?.admin}
			<span class="actions">
				<button onclick={() => (editing = t)}>{m.edit()}</button>
				<button class="danger" onclick={() => (deleting = t)}>{m.delete()}</button>
			</span>
		{/if}
	</li>
{/snippet}

<div class="page">
	{#if editing}
		{#key editing}<TypeEditor type={editing === 'new' ? null : editing} onclose={() => (editing = null)} />{/key}
	{:else}
		<h1>{m.types()}</h1>
		<p class="muted intro">{m.types_intro()}</p>
		<section class="card">
			<div class="head">
				<h2>{m.types_custom()}</h2>
				{#if workspace.user?.admin}<button class="primary" onclick={() => (editing = 'new')}>{m.type_new()}</button>{/if}
			</div>
			{#if custom.length}<ul>{#each custom as t (t.id)}{@render row(t)}{/each}</ul>{:else}<p class="muted">{m.types_custom_empty()}</p>{/if}
		</section>
		<section class="card">
			<h2>{m.types_builtin()}</h2>
			<ul>{#each builtin as t (t.id)}{@render row(t)}{/each}</ul>
		</section>
	{/if}
</div>

{#if deleting}
	{const t = $derived(deleting)}
	<Dialog title={m.delete_title({ title: t.name })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeType(t.id); await workspace.refreshTypes(); workspace.notice = m.deleted(); }}>
		{#snippet children()}<p>{m.type_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 6px; }
	.intro { max-width: 65ch; }
	section { margin-top: 18px; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
	ul { margin-top: 6px; }
	li { display: grid; grid-template-columns: 26px 170px minmax(0, 1fr) auto; align-items: center; gap: 10px; min-height: 36px; padding: 5px 4px; }
	li + li { border-top: 1px solid var(--line); }
	li > :global(svg) { color: var(--muted); }
	.name { font-weight: 500; }
	@container main (width < 640px) { li { grid-template-columns: 26px minmax(0, 1fr); } li > .muted, li > .actions { grid-column: 2; } }
</style>
