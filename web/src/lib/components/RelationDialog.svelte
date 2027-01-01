<script lang="ts">
	import { api, ApiError, type RelationType } from '#lib/api/client.ts';
	import { relationTypes } from '#lib/graph/graph.ts';
	import { relationInverse, relationLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';

	/** source steht fest; target ist vorgewählt, wenn beide Enden auf der Karte angeklickt wurden. */
	let { source, target = '', onclose, oncreated }: { source: string; target?: string; onclose: () => void; oncreated: (type: RelationType) => void } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	let other = $state(target);
	let kind = $state('runs_on');
	let note = $state('');
	const title = $derived(workspace.byId.get(source)?.title ?? '');

	// Jede Richtung ist eine eigene Auswahl, damit der Satz immer von diesem Eintrag aus zu lesen ist.
	const options = relationTypes.flatMap((t) => [
		{ value: t as string, label: relationLabel(t) },
		...(t === 'connected_to' ? [] : [{ value: `${t}<`, label: relationInverse(t) }])
	]);

	async function submit() {
		if (!other) throw new ApiError(422, 'validation', { targetId: 'required' });
		const inverse = kind.endsWith('<');
		const type = kind.replace('<', '') as RelationType;
		await api.createRelation({ sourceId: inverse ? other : source, targetId: inverse ? source : other, type, note });
		workspace.notice = m.relation_created();
		oncreated(type);
	}
</script>

<Dialog title={target ? m.map_connect_title() : m.relation_add()} submit={m.add()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		<p class="from">{title}</p>
		<div>
			<label for="{uid}-kind">{m.relation_kind()}</label>
			<select id="{uid}-kind" bind:value={kind}>{#each options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}</select>
		</div>
		<EntryPicker bind:value={other} label={m.relation_target()} error={errors.targetId ?? errors.sourceId} filter={(n) => n.id !== source} />
		<div>
			<label for="{uid}-note">{m.relation_note()}</label>
			<input id="{uid}-note" bind:value={note} maxlength="500" />
		</div>
	{/snippet}
</Dialog>

<style>
	.from { font-weight: 600; overflow-wrap: anywhere; }
</style>
