<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Rack } from '#lib/api/client.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import PlacementDialog from './PlacementDialog.svelte';

	/** Rackplatz eines Eintrags; ohne Racks bleibt der Abschnitt weg. */
	let { id, canEdit }: { id: string; canEdit: boolean } = $props();
	let racks = $state.raw<Rack[]>([]);
	let editing = $state(false);
	const rack = $derived(racks.find((r) => r.slots.some((s) => s.entry?.id === id)));
	const slot = $derived(rack?.slots.find((s) => s.entry?.id === id));
	const face = { front: m.rack_face_front, rear: m.rack_face_rear, both: m.rack_face_both };

	async function load() {
		if (!workspace.nodes.some((n) => n.typeId === 'rack')) return;
		try {
			racks = await api.racks();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	onMount(load);
	async function remove() {
		try {
			await api.unplace(id);
			await load();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

{#if racks.length && (rack || canEdit)}
	<section>
		<div class="head">
			<h3>{m.type_rack()}</h3>
			{#if canEdit}
				<Menu label={m.options_for({ name: m.type_rack() })}>
					{#snippet trigger()}<Icon name="more" />{/snippet}
					{#snippet children()}
						<li><button onclick={() => (editing = true)}>{slot ? m.move() : m.rack_place()}</button></li>
						{#if slot}<li><button onclick={remove}>{m.rack_remove()}</button></li>{/if}
					{/snippet}
				</Menu>
			{/if}
		</div>
		{#if rack && slot}
			<p><a href={nodeHref(rack.entry)}>{rack.entry.title}</a>, {m.rack_position({ unit: slot.unit, height: slot.height })}, {face[slot.face]()}</p>
		{/if}
		{#if !slot}<p class="muted">{m.rack_none()}</p>{/if}
	</section>
	{#if editing}<PlacementDialog {racks} rackId={rack?.entry.id ?? racks[0]!.entry.id} device={id} placement={slot} onclose={() => (editing = false)} onsaved={load} />{/if}
{/if}

<style>
	section { margin-top: 16px; }
	.head { display: flex; align-items: center; justify-content: space-between; }
	h3 { font-size: 13px; }
</style>
