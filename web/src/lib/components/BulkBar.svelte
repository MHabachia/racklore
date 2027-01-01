<script lang="ts">
	// Aktionen für ausgewählte Einträge. Jeder wird einzeln geändert; was scheitert, bleibt ausgewählt.
	import type { Snippet } from 'svelte';
	import { api, ApiError, type EntryType, type ListedEntry } from '#lib/api/client.ts';
	import { runEach } from '#lib/bulk.ts';
	import { errorText, optionLabel, statusLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { changeLook, changeTags, undoLook, undoMove, undoRemove, undoStatus, undoTags, type Look, type Step } from '#lib/undo.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import FolderSelect from './FolderSelect.svelte';
	import Icon from './Icon.svelte';
	import IconGrid from './IconGrid.svelte';
	import TagInput from './TagInput.svelte';

	type Item = Pick<ListedEntry, 'id' | 'title' | 'typeId' | 'status' | 'parentId'>;
	interface Props {
		items: Item[];
		selected: ReadonlySet<string>;
		onchanged: () => Promise<void>;
		/** Weitere Knöpfe der Seite. */
		children?: Snippet;
	}
	let { items, selected = $bindable(), onchanged, children }: Props = $props();

	const MANY = 200;
	const uid = $props.id();
	const chosen = $derived(items.filter((e) => selected.has(e.id)));
	let dialog = $state<'' | 'status' | 'tags' | 'move' | 'trash' | 'icon' | 'device'>('');
	let status = $state('active');
	let mode = $state<'add' | 'remove'>('add');
	let tags = $state<string[]>([]);
	let icon = $state('');
	let device = $state('');
	let parentId = $state('');
	const deviceField = (e: Item) => workspace.typeById.get(e.typeId)?.fields.find((f) => f.id === `${e.typeId}.device_type`);
	const devices = $derived(chosen.filter(deviceField));
	// Beim Öffnen gemerkt, denn nach dem Speichern ist die Auswahl leer, der Dialog aber noch offen.
	let deviceType = $state.raw<EntryType>();
	const affected = $derived(dialog === 'device' ? devices : chosen);
	let progress = $state<{ done: number; total: number } | null>(null);
	let failed = $state.raw<{ title: string; reason: string }[]>([]);

	function open(kind: typeof dialog) {
		failed = [];
		tags = [];
		dialog = kind;
	}

	/** Die Aktion meldet, ob sie etwas geändert hat. Aus den Geänderten entsteht, was sie zurücknimmt. */
	async function run(action: (e: Item) => Promise<boolean>, undo: (changed: Item[]) => Step[], { parallel, text = m.bulk_done }: { parallel?: number; text?: typeof m.bulk_done } = {}) {
		const list = affected;
		if (list.length > MANY && !confirm(m.bulk_many({ count: list.length }))) return;
		const changed: Item[] = [];
		progress = { done: 0, total: list.length };
		const errors = await runEach(list, async (e) => { if (await action(e)) changed.push(e); }, (done) => (progress = { done, total: list.length }), parallel);
		progress = null;
		failed = errors.map(({ item, error }) => ({ title: item.title, reason: errorText(error) }));
		selected = new Set(errors.map(({ item }) => item.id));
		if (errors.length < list.length) workspace.offerUndo(text({ count: list.length - errors.length }), undo(changed));
		await Promise.all([workspace.refreshTree(), onchanged()]);
	}

	function restatus() {
		const next = status;
		return run(async (e) => {
			if (e.status === next) return false;
			await api.setStatus(e.id, next);
			return true;
		}, (list) => list.map((e) => undoStatus(api, e, e.status, next)));
	}
	async function retag() {
		const change = $state.snapshot(tags);
		if (!change.length) return;
		const done = new Map<string, Awaited<ReturnType<typeof changeTags>>>();
		await run(async (e) => {
			const result = await changeTags(api, workspace.typeById, e.id, mode === 'add' ? change : [], mode === 'add' ? [] : change);
			done.set(e.id, result);
			return result.added.length + result.removed.length > 0;
		}, (list) => list.map((e) => undoTags(api, workspace.typeById, e, done.get(e.id)!)));
	}
	function move() {
		const before = workspace.children;
		const target = parentId;
		return run(async (e) => {
			await api.move(e.id, target);
			return true;
		}, (list) => undoMove(api, before, list.map((e) => e.id), target), { parallel: 1 }); // nacheinander, damit die Reihenfolge bleibt
	}
	function trash() {
		const before = workspace.children;
		return run(async (e) => {
			try {
				await api.remove(e.id);
				return true;
			} catch (error) {
				if (error instanceof ApiError && error.status === 404) return false; // jemand anderes war schneller: Ziel erreicht
				throw error;
			}
		}, (list) => undoRemove(api, before, list.map((e) => e.id)), { text: m.bulk_deleted });
	}
	async function relook(key: Look, value: string) {
		const before = new Map<string, string>();
		await run(async (e) => {
			const old = await changeLook(api, workspace.typeById, e.id, key, value);
			before.set(e.id, old);
			return old !== value;
		}, (list) => list.map((e) => undoLook(api, workspace.typeById, e, key, before.get(e.id)!, value)));
	}
	const submit = { icon: () => relook('icon', icon), device: () => relook('device_type', device), status: restatus, tags: retag, move, trash };
</script>

{#if chosen.length || failed.length}
	<div class="bar" role="region" aria-label={m.selected({ count: chosen.length })}>
		{#if failed.length}
			<div class="alert" role="alert"><strong>{m.bulk_failed()}</strong><ul>{#each failed as f, i (i)}<li>{f.title}: {f.reason}</li>{/each}</ul></div>
		{/if}
		<div class="row">
			<strong role="status">{m.selected({ count: chosen.length })}</strong>
			{#if chosen.length}
				<button onclick={() => open('status')}>{m.bulk_status()}</button>
				<button onclick={() => open('tags')}>{m.bulk_tags()}</button>
				<button onclick={() => { icon = ''; open('icon'); }}>{m.type_icon()}</button>
				{#if devices.length}<button onclick={() => { device = ''; deviceType = workspace.typeById.get(devices[0]!.typeId); open('device'); }}>{m.field_device_type()}</button>{/if}
				<button onclick={() => { parentId = chosen[0]?.parentId ?? ''; open('move'); }}>{m.move()}</button>
				{@render children?.()}
				<button class="danger" onclick={() => open('trash')}>{m.bulk_trash()}</button>
			{/if}
			<button class="quiet last" onclick={() => { selected = new Set(); failed = []; }}><Icon name="close" size={13} />{m.select_none()}</button>
		</div>
	</div>
{/if}

{#if dialog}
	<Dialog title={{ icon: m.bulk_icon, device: m.bulk_device, status: m.bulk_status, tags: m.bulk_tags_title, move: m.move, trash: m.bulk_trash }[dialog]()} submit={{ icon: m.save, device: m.save, status: m.save, tags: m.save, move: m.move, trash: m.bulk_trash }[dialog]()}
		danger={dialog === 'trash'} onsubmit={submit[dialog]} onclose={() => (dialog = '')}>
		{#snippet children()}
			{#if dialog === 'status'}
				<div><label for="{uid}-status">{m.status()}</label>
					<select id="{uid}-status" bind:value={status}>{#each ['', 'planned', 'active', 'maintenance', 'offline', 'retired'] as s (s)}<option value={s}>{statusLabel(s)}</option>{/each}</select></div>
			{:else if dialog === 'tags'}
				<fieldset><legend class="visually-hidden">{m.bulk_mode()}</legend>
					<label><input type="radio" bind:group={mode} value="add" />{m.bulk_add()}</label>
					<label><input type="radio" bind:group={mode} value="remove" />{m.bulk_remove()}</label></fieldset>
				<TagInput bind:value={tags} />
			{:else if dialog === 'icon'}<IconGrid bind:value={icon} label={m.type_icon()} fallback="" />
			{:else if dialog === 'device'}
				<div><label for="{uid}-device">{m.field_device_type()}</label>
					<select id="{uid}-device" bind:value={device}><option value="">–</option>{#each deviceType?.fields.find((f) => f.key === 'device_type')?.options ?? [] as o (o)}<option value={o}>{optionLabel(deviceType!, o)}</option>{/each}</select></div>
				{#if devices.length < chosen.length}<p class="muted">{m.bulk_device_only()}</p>{/if}
			{:else if dialog === 'move'}
				<div><label for="{uid}-folder">{m.location()}</label><FolderSelect id="{uid}-folder" bind:value={parentId} /></div>
			{:else}<p>{m.bulk_trash_text()}</p>{/if}
			<p class="muted" role="status">{progress ? m.bulk_progress(progress) : m.bulk_count({ count: affected.length })}</p>
		{/snippet}
	</Dialog>
{/if}

<style>
	.bar { position: sticky; bottom: 12px; z-index: 5; display: grid; gap: 8px; margin-top: 14px; padding: 8px 10px; border: 1px solid var(--line); border-radius: 12px; background: var(--pop); box-shadow: var(--shadow); }
	.row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
	.row strong { margin: 0 8px 0 6px; font-variant-numeric: tabular-nums; }
	.last { margin-left: auto; }
	.alert ul { max-height: 120px; overflow: auto; }
	fieldset { display: flex; gap: 18px; margin: 0; padding: 0; border: 0; }
	fieldset label { display: flex; align-items: center; gap: 7px; margin: 0; color: var(--text); font-size: 14px; }
	input[type='radio'] { width: 16px; min-height: 16px; accent-color: var(--accent); }
</style>
