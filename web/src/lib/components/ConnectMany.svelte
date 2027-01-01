<script lang="ts">
	// Mehrere Geräte in einem Schritt mit einem gemeinsamen Gegenüber verbinden.
	import { api, ApiError, type TopologyLink } from '#lib/api/client.ts';
	import { runEach } from '#lib/bulk.ts';
	import { m } from '#lib/paraglide/messages.js';
	import type { Step } from '#lib/undo.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';

	/** links = was schon verbunden ist und deshalb nicht noch einmal angelegt wird. */
	let { ids, to = '', links, onclose, onchanged }: { ids: string[]; to?: string; links: readonly TopologyLink[]; onclose: () => void; onchanged: () => Promise<unknown> } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	let target = $state(to);
	let kind = $state<'cable' | 'relation'>('cable');
	const title = (id: string) => workspace.byId.get(id)?.title ?? '';
	const done = $derived(new Set(links.filter((l) => l.relation === (kind === 'relation')).flatMap((l) => (l.a.entryId === target ? [l.b.entryId] : l.b.entryId === target ? [l.a.entryId] : []))));
	const open = $derived(ids.filter((id) => id !== target && !done.has(id)));

	async function submit() {
		if (!target) throw new ApiError(422, 'validation', { target: 'required' });
		const undo: Step[] = [];
		const errors = await runEach(open, async (id) => {
			if (kind === 'cable') {
				const c = await api.createCable({ a: { entryId: id, port: '' }, b: { entryId: target, port: '' }, untagged: 0, tagged: [], medium: '', speed: 0, label: '', note: '' });
				undo.push({ title: title(id), run: () => api.removeCable(c.id) });
			} else {
				const r = await api.createRelation({ sourceId: id, targetId: target, type: 'connected_to', note: '' });
				undo.push({ title: title(id), run: () => api.removeRelation(r.id) });
			}
		});
		if (undo.length) workspace.offerUndo(m.plan_connected({ count: undo.length }), undo);
		await onchanged();
		if (errors.length) throw errors[0]!.error; // der Dialog bleibt offen, ein neuer Versuch gilt nur noch dem Rest
	}
</script>

<Dialog title={m.plan_connect_title({ count: ids.length })} submit={m.add()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		<EntryPicker bind:value={target} label={m.cable_to()} error={errors.target} filter={(n) => workspace.typeById.get(n.typeId ?? '')?.category !== 'doc'} />
		<div>
			<label for="{uid}-kind">{m.relation_kind()}</label>
			<select id="{uid}-kind" bind:value={kind}><option value="cable">{m.plan_kind_cable()}</option><option value="relation">{m.plan_kind_relation()}</option></select>
		</div>
		{#if target}<p class="muted" role="status">{m.plan_connect_count({ count: open.length })}</p>{/if}
	{/snippet}
</Dialog>
