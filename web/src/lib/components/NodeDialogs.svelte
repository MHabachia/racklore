<script lang="ts" module>
	import type { TreeNode } from '#lib/api/client.ts';
	export type Action = { kind: 'entry' | 'folder'; parentId: string; typeId?: string } | { kind: 'rename' | 'move' | 'delete' | 'duplicate'; node: TreeNode };
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, type EntryType, type Relation } from '#lib/api/client.ts';
	import { copyOf } from '#lib/input.ts';
	import { categoryLabel, errorText, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { ancestors, descendantCount, folderOptions } from '#lib/tree.ts';
	import { undoMove, undoRemove } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import FieldInput from './FieldInput.svelte';
	import FolderSelect from './FolderSelect.svelte';

	interface Props {
		action: Action;
		onclose: () => void;
		/** Nach dem Umbenennen, damit die offene Seite ihren Stand neu lädt. */
		onchanged?: () => void;
	}
	let { action, onclose, onchanged }: Props = $props();

	const uid = $props.id();
	// Der Dialog wird je Aktion neu erzeugt; die Startwerte sollen sich danach nicht mehr ändern.
	// svelte-ignore state_referenced_locally
	const initial = action;
	let title = $state(initial.kind === 'rename' ? initial.node.title : initial.kind === 'duplicate' ? m.duplicate_name({ title: initial.node.title }).slice(0, 200) : '');
	let parentId = $state('node' in initial ? (initial.kind === 'duplicate' ? writable(initial.node.parentId) : initial.node.parentId) : initial.parentId);
	/** Ein lesbarer Eintrag kann in einem Ordner liegen, in den man nicht schreiben darf. */
	function writable(folder: string) {
		if (folder ? workspace.byId.get(folder)?.canEdit : workspace.canEditRoot) return folder;
		return workspace.canEditRoot ? '' : (folderOptions(workspace.children)[0]?.id ?? '');
	}
	let withBody = $state(true);
	let withHost = $state(true);
	let hosts = $state.raw<Relation[]>([]);
	onMount(async () => {
		if (initial.kind !== 'duplicate') return;
		try {
			hosts = (await api.graph({ root: initial.node.id, depth: 1 })).relations.filter((r) => r.type === 'runs_on' && r.sourceId === initial.node.id);
		} catch (e) {
			workspace.notice = errorText(e); // dann fehlt nur das Kästchen
		}
	});
	let typeId = $state(initial.kind === 'entry' && initial.typeId ? initial.typeId : workspace.typeById.has('host') ? 'host' : (workspace.types[0]?.id ?? ''));
	let templateId = $state('');
	let values = $state<Record<string, string>>({});

	const type = $derived(workspace.typeById.get(typeId));
	const templates = $derived(workspace.library.filter((i) => i.kind === 'template' && (!i.typeId || i.typeId === typeId)));
	const required = $derived(type?.fields.filter((f) => f.required) ?? []);
	const groups = $derived(
		(['infra', 'doc', 'custom'] as const)
			.map((c) => ({ category: c, types: workspace.types.filter((t: EntryType) => t.category === c) }))
			.filter((g) => g.types.length)
	);

	async function create() {
		if (initial.kind === 'folder') {
			const n = await api.createFolder(parentId, title);
			await workspace.refreshTree();
			workspace.reveal(n.id);
			workspace.setExpanded(n.id, true);
			await goto(nodeHref(n));
			return;
		}
		const fields = Object.fromEntries(required.map((f) => [f.key, values[f.key] ?? '']));
		const e = await api.createEntry(parentId, typeId, { title, status: '', body: templates.find((t) => t.id === templateId)?.body ?? '', fields, interfaces: [], ports: [] });
		await workspace.refreshTree();
		workspace.reveal(e.id);
		await goto(nodeHref(e));
	}

	async function duplicate(node: TreeNode) {
		const source = await api.entry(node.id);
		const e = await api.createEntry(parentId, source.typeId, copyOf(source, workspace.typeById.get(source.typeId), title, withBody));
		// Der Eintrag steht schon. Ein Fehler hier darf nicht dazu verleiten, ihn ein zweites Mal anzulegen.
		try {
			if (withHost) for (const r of hosts) await api.createRelation({ sourceId: e.id, targetId: r.targetId, type: r.type, note: r.note });
		} catch {
			workspace.notice = m.duplicate_no_relation();
		}
		await workspace.refreshTree();
		workspace.reveal(e.id);
		await goto(nodeHref(e));
	}

	async function rename(node: TreeNode) {
		await api.rename(node.id, title);
		await workspace.refreshTree();
		onchanged?.();
	}

	async function move(node: TreeNode) {
		const steps = undoMove(api, workspace.children, [node.id], parentId);
		await api.move(node.id, parentId);
		await workspace.refreshTree();
		workspace.reveal(node.id);
		workspace.offerUndo(m.moved({ target: workspace.byId.get(parentId)?.title ?? m.top_level() }), steps);
	}

	async function remove(node: TreeNode) {
		const open = page.params.id;
		const leaves = open === node.id || ancestors(workspace.byId, open ?? '').some((a) => a.id === node.id);
		let steps = undoRemove(api, workspace.children, [node.id]);
		try {
			await api.remove(node.id);
		} catch (e) {
			if (!(e instanceof ApiError && e.status === 404)) throw e;
			steps = []; // jemand anderes hat gelöscht: Ziel erreicht, aber nicht unsere Aktion
		}
		const parent = workspace.byId.get(node.parentId);
		if (leaves) await goto(parent ? nodeHref(parent) : '/');
		await workspace.refreshTree();
		workspace.offerUndo(m.deleted(), steps);
	}
</script>

{#snippet problem(id: string, text: string | undefined)}
	{#if text}<p class="problem" id="{uid}-{id}-problem">{text}</p>{/if}
{/snippet}

{#snippet titleField(errors: Record<string, string>)}
	<div>
		<label for="{uid}-title">{m.title()}</label>
		<!-- svelte-ignore a11y_autofocus -->
		<input id="{uid}-title" bind:value={title} maxlength="200" autofocus autocomplete="off"
			aria-invalid={!!errors.title} aria-describedby={errors.title ? `${uid}-title-problem` : undefined} />
		{@render problem('title', errors.title)}
	</div>
{/snippet}

{#if initial.kind === 'entry' || initial.kind === 'folder'}
	<Dialog title={initial.kind === 'entry' ? m.new_entry() : m.new_folder()}
		submit={initial.kind === 'entry' ? m.create_entry() : m.create_folder()} onsubmit={create} {onclose}>
		{#snippet children(errors)}
			{@render titleField(errors)}
			{#if initial.kind === 'entry'}
				<div>
					<label for="{uid}-type">{m.type()}</label>
					<select id="{uid}-type" bind:value={typeId}>
						{#each groups as g (g.category)}
							<optgroup label={categoryLabel(g.category)}>
								{#each g.types as t (t.id)}<option value={t.id}>{typeName(t)}</option>{/each}
							</optgroup>
						{/each}
					</select>
				</div>
				{#if templates.length}
					<div>
						<label for="{uid}-template">{m.template()}</label>
						<select id="{uid}-template" bind:value={templateId}>
							<option value="">{m.template_none()}</option>
							{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
						</select>
					</div>
				{/if}
			{/if}
			<div>
				<label for="{uid}-parent">{m.location()}</label>
				<FolderSelect id="{uid}-parent" bind:value={parentId} />
			</div>
			{#if initial.kind === 'entry' && type}
				{#each required as f (f.id)}
					<FieldInput {type} field={f} bind:value={() => values[f.key] ?? '', (v) => (values[f.key] = v)} error={errors[`fields.${f.key}`]} />
				{/each}
			{/if}
		{/snippet}
	</Dialog>
{:else if initial.kind === 'duplicate'}
	<Dialog title={m.duplicate_title({ title: initial.node.title })} submit={m.duplicate()} onsubmit={() => duplicate(initial.node)} {onclose}>
		{#snippet children(errors)}
			{@render titleField(errors)}
			<div>
				<label for="{uid}-parent">{m.location()}</label>
				<FolderSelect id="{uid}-parent" bind:value={parentId} />
			</div>
			<label class="check"><input type="checkbox" bind:checked={withBody} />{m.duplicate_body()}</label>
			{#if hosts.length}<label class="check"><input type="checkbox" bind:checked={withHost} />{m.duplicate_runs_on()}</label>{/if}
			<p class="muted">{m.duplicate_hint()}</p>
		{/snippet}
	</Dialog>
{:else if initial.kind === 'rename'}
	<Dialog title={m.rename_title({ title: initial.node.title })} submit={m.rename()} onsubmit={() => rename(initial.node)} {onclose}>
		{#snippet children(errors)}{@render titleField(errors)}{/snippet}
	</Dialog>
{:else if initial.kind === 'move'}
	<Dialog title={m.move_title({ title: initial.node.title })} submit={m.move()} onsubmit={() => move(initial.node)} {onclose}>
		{#snippet children()}
			<div>
				<label for="{uid}-target">{m.location()}</label>
				<FolderSelect id="{uid}-target" bind:value={parentId} exclude={initial.node.id} />
			</div>
		{/snippet}
	</Dialog>
{:else if initial.kind === 'delete'}
	<Dialog title={m.delete_title({ title: initial.node.title })} submit={m.delete()} danger onsubmit={() => remove(initial.node)} {onclose}>
		{#snippet children()}
			<p>
				{initial.node.kind === 'folder'
					? m.delete_folder_text({ count: descendantCount(workspace.children, initial.node.id) })
					: m.delete_entry_text()}
			</p>
		{/snippet}
	</Dialog>
{/if}
