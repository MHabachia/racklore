<script lang="ts">
	import { api, type EntryType, type Field } from '#lib/api/client.ts';
	import { errorText, fieldErrors, kindLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import Icon from './Icon.svelte';
	import IconGrid from './IconGrid.svelte';
	import TextField from './TextField.svelte';

	let { type, onclose }: { type: EntryType | null; onclose: () => void } = $props();

	const kinds: Field['kind'][] = ['text', 'number', 'select', 'date', 'url', 'size', 'ip', 'cidr', 'bool', 'ref', 'interfaces', 'ports'];
	type Item = { id: string; label: string; kind: Field['kind']; options: string; required: boolean };

	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	const before = type;
	let name = $state(before?.name ?? '');
	let icon = $state(before?.icon ?? 'device');
	let fields = $state<Item[]>(
		(before?.fields ?? []).map((f) => ({ id: f.id, label: f.label, kind: f.kind, options: f.options.join(', '), required: f.required }))
	);
	let error = $state('');
	let errors = $state.raw<Record<string, string>>({});
	let confirming = $state(false);
	let busy = $state(false);

	const lost = $derived((before?.fields ?? []).filter((f) => !fields.some((x) => x.id === f.id)).map((f) => f.label));

	function swap(i: number, j: number) {
		const a = fields[i], b = fields[j];
		if (a && b) [fields[i], fields[j]] = [b, a];
	}

	async function save() {
		const body = {
			name, icon,
			fields: fields.map((f) => ({
				...(f.id ? { id: f.id } : {}), label: f.label, kind: f.kind, required: f.required,
				options: f.kind === 'select' ? f.options.split(',').map((o) => o.trim()).filter(Boolean) : []
			}))
		};
		busy = true;
		error = '';
		errors = {};
		try {
			await (before ? api.updateType(before.id, body) : api.createType(body));
			await workspace.refreshTypes();
			workspace.notice = m.saved();
			onclose();
		} catch (e) {
			error = errorText(e);
			errors = fieldErrors(e);
		} finally {
			busy = false;
		}
	}

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (lost.length) confirming = true;
		else void save();
	}
</script>

<form class="stack" onsubmit={submit} novalidate>
	<h1>{before ? m.type_edit() : m.type_new()}</h1>
	<div class="name"><TextField label={m.type_name()} bind:value={name} maxlength={64} error={errors.name} /></div>
	<div class="look"><span class="label" aria-hidden="true">{m.type_icon()}</span><IconGrid bind:value={icon} label={m.type_icon()} /></div>
	<h2>{m.type_fields()}</h2>
	{#each fields as f, i (f)}
		<div class="field">
			<TextField label={m.type_field_label()} bind:value={f.label} maxlength={64} error={errors[`fields[${i}].label`]} />
			<div>
				<label for="{uid}-k{i}">{m.type_field_kind()}</label>
				<!-- Die Art bestehender Felder steht fest, weil gespeicherte Werte sonst nicht mehr passen. -->
				<select id="{uid}-k{i}" bind:value={f.kind} disabled={!!f.id}>
					{#each kinds as k (k)}<option value={k}>{kindLabel(k)}</option>{/each}
				</select>
				{#if errors[`fields[${i}].kind`]}<p class="problem">{errors[`fields[${i}].kind`]}</p>{/if}
			</div>
			<div class="tools">
				<button type="button" class="icon" disabled={i === 0} onclick={() => swap(i, i - 1)} aria-label={m.type_field_up({ label: f.label })}><Icon name="up" /></button>
				<button type="button" class="icon" disabled={i === fields.length - 1} onclick={() => swap(i, i + 1)} aria-label={m.type_field_down({ label: f.label })}><Icon name="down" /></button>
				<button type="button" class="icon" onclick={() => fields.splice(i, 1)} aria-label={m.type_field_remove({ label: f.label })}><Icon name="close" /></button>
			</div>
			{#if f.kind === 'select'}
				<div class="options"><TextField label={m.type_field_options()} bind:value={f.options} error={errors[`fields[${i}].options`]} /></div>
			{/if}
			{#if f.kind !== 'interfaces' && f.kind !== 'ports'}
				<label class="check"><input type="checkbox" bind:checked={f.required} />{m.type_required()}</label>
			{/if}
		</div>
	{/each}
	<div><button type="button" onclick={() => fields.push({ id: '', label: '', kind: 'text', options: '', required: false })}><Icon name="plus" />{m.type_field_add()}</button></div>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	<div class="actions">
		<button class="primary" disabled={busy}>{m.save()}</button>
		<button type="button" onclick={onclose}>{m.cancel()}</button>
	</div>
</form>

{#if confirming}
	<Dialog title={m.type_loss_title()} submit={m.save()} danger onsubmit={save} onclose={() => (confirming = false)}>
		{#snippet children()}<p>{m.type_loss_text({ labels: lost.join(', ') })}</p>{/snippet}
	</Dialog>
{/if}

<style>
	h1 { font-size: 20px; }
	.name { max-width: 360px; }
	.look { max-width: 560px; }
	.field { display: grid; grid-template-columns: minmax(0, 1fr) 210px auto; gap: 8px 12px; align-items: start; padding: 10px 0 12px; border-top: 1px solid var(--line); }
	.tools { display: flex; padding-top: 20px; }
	.options { grid-column: 1 / 3; }
	.check { display: flex; grid-column: 1; align-items: center; gap: 7px; margin: 0; color: var(--text); font-size: 13.5px; }
	@container main (width < 640px) { .field { grid-template-columns: minmax(0, 1fr); } .options, .check { grid-column: 1; } .tools { padding: 0; } }
</style>
