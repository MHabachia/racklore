<script lang="ts">
	import { ApiError, type AcceptChoice, type Proposal } from '#lib/api/client.ts';
	import { machineTypes } from '#lib/finds.ts';
	import { optionLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';
	import FolderSelect from './FolderSelect.svelte';
	import TextField from './TextField.svelte';

	/** Ein einzelner Fund lässt sich noch anpassen, mehrere werden wie vorgeschlagen übernommen. */
	let { finds, onaccept, onclose }: { finds: Proposal[]; onaccept: (choices: AcceptChoice[]) => Promise<void>; onclose: () => void } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	const first = finds[0]!;
	// svelte-ignore state_referenced_locally
	const single = finds.length === 1;
	let link = $state(!!first.match);
	let entryId = $state(first.match?.id ?? '');
	let title = $state(first.title);
	let typeId = $state(first.typeId);
	let deviceType = $state(first.deviceType);
	let parentId = $state(first.parentId);
	let folder = $state('suggested'); // für mehrere
	const machine = machineTypes.includes(first.typeId);
	const type = $derived(workspace.typeById.get(typeId));
	const kinds = $derived(type?.fields.find((f) => f.key === 'device_type'));
	const fresh = $derived(finds.filter((f) => !f.match).length);

	async function submit() {
		if (!single) {
			await onaccept(finds.map((f) => (f.match ? { key: f.key, entryId: f.match.id } : { key: f.key, title: f.title, typeId: f.typeId, deviceType: f.deviceType, parentId: folder === 'suggested' ? f.parentId : parentId })));
		} else if (link) {
			if (!entryId) throw new ApiError(422, 'validation', { entryId: 'required' });
			await onaccept([{ key: first.key, entryId }]);
		} else {
			if (!title.trim()) throw new ApiError(422, 'validation', { title: 'required' });
			await onaccept([{ key: first.key, title, typeId, deviceType: kinds ? deviceType : '', parentId }]);
		}
	}
</script>

<Dialog title={single ? first.title : m.found_accept_count({ count: finds.length })} submit={m.found_accept()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		{#if !single}
			<p>{m.found_bulk_text({ fresh, linked: finds.length - fresh })} {#if fresh < finds.length}{m.found_link_hint()}{/if}</p>
			{#if fresh}
				<fieldset>
					<legend class="label">{m.folder()}</legend>
					<label class="check"><input type="radio" value="suggested" bind:group={folder} />{m.found_folder_suggested()}</label>
					<label class="check"><input type="radio" value="fixed" bind:group={folder} aria-label={m.folder()} /><FolderSelect id="{uid}-folder" bind:value={() => parentId, (v) => { parentId = v; folder = 'fixed'; }} /></label>
				</fieldset>
			{/if}
		{:else}
			<fieldset>
				<label class="check"><input type="radio" value={false} bind:group={link} />{m.found_create()}</label>
				<label class="check"><input type="radio" value={true} bind:group={link} />{m.found_link()}</label>
			</fieldset>
			{#if link}
				<EntryPicker bind:value={entryId} label={m.found_entry()} error={errors.entryId} filter={(n) => (machine ? machineTypes.includes(n.typeId) : n.typeId === first.typeId)} />
				<p class="muted">{m.found_link_hint()}</p>
			{:else}
				<TextField label={m.title()} bind:value={title} maxlength={200} autocomplete="off" error={errors.title} />
				{#if machine}
					<div><label for="{uid}-type">{m.type()}</label>
						<select id="{uid}-type" bind:value={typeId}>{#each machineTypes as t (t)}{const known = $derived(workspace.typeById.get(t))}{#if known}<option value={t}>{typeName(known)}</option>{/if}{/each}</select></div>
				{/if}
				{#if kinds && type}
					<div><label for="{uid}-kind">{m.field_device_type()}</label>
						<select id="{uid}-kind" bind:value={deviceType}><option value="">{m.none()}</option>{#each kinds.options ?? [] as o (o)}<option value={o}>{optionLabel(type, o)}</option>{/each}</select></div>
				{/if}
				<div><label for="{uid}-folder">{m.folder()}</label><FolderSelect id="{uid}-folder" bind:value={parentId} /></div>
			{/if}
		{/if}
	{/snippet}
</Dialog>

<style>
	fieldset { display: grid; gap: 4px; margin: 0; padding: 0; border: 0; }
	.check { display: flex; align-items: center; gap: 8px; min-height: 28px; margin: 0; color: var(--text); font-size: 13.5px; }
	.check > :global(select) { flex: 1; min-width: 0; }
</style>
