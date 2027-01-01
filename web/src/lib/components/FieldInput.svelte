<script lang="ts">
	import type { EntryType, Field } from '#lib/api/client.ts';
	import { fieldLabel, optionLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	interface Props {
		type: EntryType;
		field: Field;
		value: string;
		error?: string;
	}
	let { type, field, value = $bindable(), error }: Props = $props();

	const uid = $props.id();
	const entries = $derived(
		field.kind === 'ref' ? workspace.nodes.filter((n) => n.kind === 'entry').sort((a, b) => a.title.localeCompare(b.title)) : []
	);
	const technical = $derived(field.kind === 'ip' || field.kind === 'cidr' || field.kind === 'url' || field.key === 'path');
	const describedBy = $derived(error ? `${uid}-problem` : undefined);
</script>

<div>
	<label for={uid}>{fieldLabel(type, field)}{field.required ? ' *' : ''}</label>
	{#if field.kind === 'select' || field.kind === 'bool' || field.kind === 'ref'}
		<select id={uid} bind:value aria-invalid={!!error} aria-describedby={describedBy}>
			<option value="">{m.none()}</option>
			{#if field.kind === 'select'}
				{#if value && !field.options.includes(value)}<option {value}>{value}</option>{/if}
				{#each field.options as o (o)}<option value={o}>{optionLabel(type, o)}</option>{/each}
			{:else if field.kind === 'bool'}
				<option value="true">{m.yes()}</option>
				<option value="false">{m.no()}</option>
			{:else}
				{#if value && !workspace.byId.has(value)}<option {value}>{m.no_access()}</option>{/if}
				{#each entries as e (e.id)}<option value={e.id}>{e.title}</option>{/each}
			{/if}
		</select>
	{:else}
		<input id={uid} type={field.kind === 'date' ? 'date' : 'text'} bind:value class={{ mono: technical }} autocomplete="off"
			inputmode={field.kind === 'number' ? 'decimal' : field.kind === 'url' ? 'url' : undefined}
			placeholder={field.kind === 'size' ? m.size_hint() : undefined}
			spellcheck={technical ? 'false' : undefined} aria-invalid={!!error} aria-describedby={describedBy} />
	{/if}
	{#if error}<p class="problem" id="{uid}-problem">{error}</p>{/if}
</div>
