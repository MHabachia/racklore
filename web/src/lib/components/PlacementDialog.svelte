<script lang="ts">
	import { api, ApiError, type Placement, type Rack } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';

	interface Props {
		racks: Rack[];
		rackId: string;
		/** Leer, wenn das Gerät erst gewählt wird. */
		device?: string;
		placement?: Placement;
		onclose: () => void;
		onsaved: () => void;
	}
	let { racks, rackId, device = '', placement, onclose, onsaved }: Props = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	let rack = $state(rackId);
	// svelte-ignore state_referenced_locally
	let id = $state(device);
	// svelte-ignore state_referenced_locally
	let place = $state<Placement>({ unit: placement?.unit ?? 1, height: placement?.height ?? 1, face: placement?.face ?? 'front' });
	const mountable = (n: { typeId: string; canEdit: boolean }) => n.canEdit && n.typeId !== 'rack' && workspace.typeById.get(n.typeId)?.category !== 'doc';

	async function submit() {
		if (!id) throw new ApiError(422, 'validation', { device: 'required' });
		// Ein geleertes Zahlenfeld liefert null.
		if (!Number.isInteger(place.unit)) throw new ApiError(422, 'validation', { unit: 'invalid_number' });
		if (!Number.isInteger(place.height)) throw new ApiError(422, 'validation', { height: 'invalid_number' });
		await api.place(id, rack, $state.snapshot(place));
		workspace.notice = m.saved();
		onsaved();
	}
</script>

<Dialog title={m.rack_place_title()} submit={m.save()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		{#if device}<p><strong>{workspace.byId.get(device)?.title}</strong></p>
		{:else}<EntryPicker bind:value={id} label={m.rack_device()} error={errors.device} filter={mountable} />{/if}
		<div>
			<label for="{uid}-rack">{m.type_rack()}</label>
			<select id="{uid}-rack" bind:value={rack} aria-invalid={!!errors.rackId}>{#each racks as r (r.entry.id)}<option value={r.entry.id}>{r.entry.title}</option>{/each}</select>
			{#if errors.rackId}<p class="problem">{errors.rackId}</p>{/if}
		</div>
		<div class="row">
			<div><label for="{uid}-unit">{m.rack_unit()}</label><input id="{uid}-unit" type="number" min="1" max="100" bind:value={place.unit} aria-invalid={!!errors.unit} /></div>
			<div><label for="{uid}-height">{m.rack_height()}</label><input id="{uid}-height" type="number" min="1" max="100" bind:value={place.height} aria-invalid={!!errors.height} /></div>
			<div><label for="{uid}-face">{m.rack_face()}</label><select id="{uid}-face" bind:value={place.face}><option value="front">{m.rack_face_front()}</option><option value="rear">{m.rack_face_rear()}</option><option value="both">{m.rack_face_both()}</option></select></div>
		</div>
		{#if errors.unit ?? errors.height}<p class="problem">{errors.unit ?? errors.height}</p>{/if}
	{/snippet}
</Dialog>

<style>
	.row { display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); align-items: end; gap: 10px; }
</style>
