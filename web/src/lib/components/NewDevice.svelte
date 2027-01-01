<script lang="ts">
	import { api } from '#lib/api/client.ts';
	import { errorText, optionLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { folderOptions } from '#lib/tree.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';
	import FolderSelect from './FolderSelect.svelte';

	let { onclose, oncreated }: { onclose: () => void; oncreated: (id: string) => Promise<void> } = $props();
	const uid = $props.id();
	const type = $derived(workspace.typeById.get('device'));
	let title = $state('');
	let device = $state('switch');
	let peer = $state('');
	let parentId = $state(workspace.canEditRoot ? '' : (folderOptions(workspace.children)[0]?.id ?? ''));

	async function submit() {
		const made = await api.createEntry(parentId, 'device', { title, status: '', body: '', fields: { device_type: device }, interfaces: [], ports: [] });
		// Das Gerät steht schon. Ein Fehler hier darf nicht dazu verleiten, es ein zweites Mal anzulegen.
		try {
			if (peer) await api.createCable({ a: { entryId: made.id, port: '' }, b: { entryId: peer, port: '' }, untagged: 0, tagged: [], medium: '', speed: 0, label: '', note: '' });
		} catch (e) {
			workspace.notice = errorText(e);
		}
		await workspace.refreshTree();
		await oncreated(made.id);
	}
</script>

<Dialog title={m.plan_new_title()} submit={m.create()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		<div>
			<label for="{uid}-title">{m.title()}</label>
			<input id="{uid}-title" bind:value={title} maxlength="200" required aria-invalid={!!errors.title} />
			{#if errors.title}<p class="problem">{errors.title}</p>{/if}
		</div>
		<div>
			<label for="{uid}-device">{m.field_device_type()}</label>
			<select id="{uid}-device" bind:value={device}>{#each type?.fields.find((f) => f.key === 'device_type')?.options ?? [] as o (o)}<option value={o}>{optionLabel(type!, o)}</option>{/each}</select>
		</div>
		<EntryPicker bind:value={peer} label={m.plan_new_peer()} filter={(n) => workspace.typeById.get(n.typeId ?? '')?.category !== 'doc'} />
		<p class="muted">{m.plan_new_text()}</p>
		<div><label for="{uid}-folder">{m.location()}</label><FolderSelect id="{uid}-folder" bind:value={parentId} /></div>
	{/snippet}
</Dialog>
