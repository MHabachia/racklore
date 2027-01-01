<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { api, type LibraryInput, type LibraryItem } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import BodyEditor from '#lib/editor/BodyEditor.svelte';
	import { errorText, fieldErrors, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	let editing = $state<{ id: string; item: LibraryInput } | null>(null);
	let original = '';
	let deleting = $state.raw<LibraryItem | null>(null);
	let error = $state('');
	let errors = $state.raw<Record<string, string>>({});
	let busy = $state(false);
	const uid = $props.id();

	const groups = $derived(
		(['template', 'snippet'] as const).map((kind) => ({ kind, items: workspace.library.filter((i) => i.kind === kind) }))
	);
	const dirty = () => editing !== null && JSON.stringify(editing.item) !== original;

	function open(id: string, { kind, typeId, name, body }: LibraryInput) {
		const item = { kind, typeId, name, body };
		original = JSON.stringify(item);
		editing = { id, item };
		error = '';
		errors = {};
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!editing || busy) return;
		busy = true;
		try {
			await api.saveLibraryItem(editing.id, $state.snapshot(editing.item));
			editing = null;
			workspace.notice = m.saved();
			await workspace.refreshLibrary();
		} catch (e) {
			error = errorText(e);
			errors = fieldErrors(e);
		} finally {
			busy = false;
		}
	}

	beforeNavigate((navigation) => {
		if (!dirty()) return;
		if (navigation.type === 'leave' || !confirm(m.unsaved())) navigation.cancel();
	});
</script>

<svelte:head><title>{m.library()} – Racklore</title></svelte:head>

<div class="page">
	{#if editing}
		{const template = $derived(editing.item.kind === 'template')}
		<h1>{editing.id ? (template ? m.template_edit() : m.snippet_edit()) : template ? m.template_new() : m.snippet_new()}</h1>
		<form class="stack" onsubmit={save} novalidate>
			<div class="fields">
				<TextField label={m.name()} bind:value={editing.item.name} error={errors.name} maxlength={200} autocomplete="off" />
				{#if template}
					<div>
						<label for="{uid}-type">{m.type()}</label>
						<select id="{uid}-type" bind:value={editing.item.typeId}>
							<option value="">{m.template_any()}</option>
							{#each workspace.types as t (t.id)}<option value={t.id}>{typeName(t)}</option>{/each}
						</select>
					</div>
				{/if}
			</div>
			<BodyEditor bind:value={editing.item.body} label={m.body_label()} />
			{#if errors.body}<p class="problem">{errors.body}</p>{/if}
			{#if error}<p class="alert" role="alert">{error}</p>{/if}
			<div class="actions">
				<button class="primary" disabled={busy}>{m.save()}</button>
				<button type="button" onclick={() => { if (!dirty() || confirm(m.unsaved())) editing = null; }}>{m.cancel()}</button>
			</div>
		</form>
	{:else}
		<h1>{m.library()}</h1>
		<p class="muted intro">{m.library_intro()}</p>
		{#each groups as g (g.kind)}
			{const template = $derived(g.kind === 'template')}
			<section class="card">
				<div class="head">
					<h2>{template ? m.templates() : m.snippets()}</h2>
					{#if workspace.canEditLibrary}
						<button onclick={() => open('', { kind: g.kind, typeId: '', name: '', body: '' })}><Icon name="plus" />{template ? m.template_new() : m.snippet_new()}</button>
					{/if}
				</div>
				{#if g.items.length}
					<ul>
						{#each g.items as i (i.id)}
							<li>
								<span class="name">{i.name}</span>
								{#if template}<span class="muted">{i.typeId ? typeName(workspace.typeById.get(i.typeId) ?? workspace.types[0]!) : m.template_any()}</span>{/if}
								{#if workspace.canEditLibrary}
									<span class="actions">
										<button onclick={() => open(i.id, i)}>{m.edit()}</button>
										<button class="danger" onclick={() => (deleting = i)}>{m.delete()}</button>
									</span>
								{/if}
							</li>
						{/each}
					</ul>
				{:else}<p class="muted">{template ? m.templates_empty() : m.snippets_empty()}</p>{/if}
			</section>
		{/each}
	{/if}
</div>

{#if deleting}
	{const i = $derived(deleting)}
	<Dialog title={m.delete_title({ title: i.name })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeLibraryItem(i.id); await workspace.refreshLibrary(); workspace.notice = m.deleted(); }}>
		{#snippet children()}<p>{i.kind === 'snippet' ? m.library_delete_text() : m.template_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 10px; }
	.intro { max-width: 65ch; }
	section { margin-top: 18px; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
	.fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px; }
	li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; min-height: 40px; padding: 5px 4px; }
	li + li { border-top: 1px solid var(--line); }
	li .actions { margin-left: auto; }
	.name { font-weight: 500; overflow-wrap: anywhere; }
</style>
