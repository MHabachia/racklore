<script lang="ts">
	import { api, ApiError, type Cable } from '#lib/api/client.ts';
	import { formatSpeed, formatVlans, media, parseVlans, seenFrom, speeds } from '#lib/cable.ts';
	import { mediumLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import EntryPicker from './EntryPicker.svelte';

	/** from steht fest, sofern angegeben. cable = vorhandenes Kabel ändern. */
	let { from = '', to = '', cable, onclose, onchanged }: { from?: string; to?: string; cable?: Cable; onclose: () => void; onchanged: () => unknown } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	const ends = cable && seenFrom(cable, from);
	// svelte-ignore state_referenced_locally
	const fixed = ends?.own.entryId ?? from;
	let own = $state(fixed);
	let ownPort = $state(ends?.own.port ?? '');
	// svelte-ignore state_referenced_locally
	let peer = $state(ends?.peer.entryId ?? to);
	let peerPort = $state(ends?.peer.port ?? '');
	// svelte-ignore state_referenced_locally
	let untagged = $state(cable?.untagged ? String(cable.untagged) : '');
	// svelte-ignore state_referenced_locally
	let tagged = $state(formatVlans(cable?.tagged ?? []));
	// svelte-ignore state_referenced_locally
	let medium = $state<Cable['medium']>(cable?.medium ?? '');
	// svelte-ignore state_referenced_locally
	let speed = $state(String(cable?.speed ?? 0));
	// svelte-ignore state_referenced_locally
	let label = $state(cable?.label ?? '');
	// svelte-ignore state_referenced_locally
	let note = $state(cable?.note ?? '');

	const title = (id: string) => workspace.byId.get(id)?.title ?? '';
	const infra = (typeId = '') => workspace.typeById.get(typeId)?.category !== 'doc';
	const choices = $derived([...new Set([...speeds, Number(speed)])].filter(Boolean).sort((a, b) => a - b));

	async function submit() {
		const bad: Record<string, string> = {};
		const native = untagged.trim() ? parseVlans(untagged) : [];
		const list = parseVlans(tagged);
		if (!own) bad.own = 'required';
		if (!peer) bad.peer = 'required';
		if (!native || native.length > 1) bad.untagged = 'invalid_vlan';
		if (!list) bad.tagged = 'invalid_vlan';
		if (Object.keys(bad).length) throw new ApiError(422, 'validation', bad);
		const input = { a: { entryId: own, port: ownPort }, b: { entryId: peer, port: peerPort }, untagged: native![0] ?? 0, tagged: list!, medium, speed: Number(speed), label, note };
		if (cable) await api.updateCable(cable.id, input);
		else await api.createCable(input);
		workspace.notice = cable ? m.cable_saved() : m.cable_created();
		await onchanged();
	}
</script>

<Dialog title={cable ? m.cable_edit() : m.cable_add()} submit={cable ? m.save() : m.add()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		{#if fixed}<p class="from">{title(fixed)}</p>
		{:else}<EntryPicker bind:value={own} label={m.cable_from()} error={errors.own} filter={(n) => n.id !== peer && infra(n.typeId)} />{/if}
		<div>
			<label for="{uid}-own">{own ? m.cable_port_own({ title: title(own) }) : m.cable_port_unnamed()}</label>
			<input id="{uid}-own" bind:value={ownPort} maxlength="60" placeholder={m.cable_port_hint()} aria-invalid={!!errors['a.port']} />
			{#if errors['a.port']}<p class="problem">{errors['a.port']}</p>{/if}
		</div>
		<EntryPicker bind:value={peer} label={m.cable_to()} error={errors.peer ?? errors['b.entryId']} filter={(n) => n.id !== own && infra(n.typeId)} />
		<div>
			<label for="{uid}-peer">{peer ? m.cable_port_own({ title: title(peer) }) : m.cable_port_peer()}</label>
			<input id="{uid}-peer" bind:value={peerPort} maxlength="60" placeholder={m.cable_port_hint()} aria-invalid={!!errors['b.port']} />
			{#if errors['b.port']}<p class="problem">{errors['b.port']}</p>{/if}
		</div>
		<fieldset>
			<div class="pair">
				<div>
					<label for="{uid}-untagged">{m.cable_untagged()}</label>
					<input id="{uid}-untagged" bind:value={untagged} inputmode="numeric" maxlength="4" aria-invalid={!!errors.untagged} aria-describedby="{uid}-vlan" />
					{#if errors.untagged}<p class="problem">{errors.untagged}</p>{/if}
				</div>
				<div>
					<label for="{uid}-tagged">{m.cable_tagged()}</label>
					<input id="{uid}-tagged" bind:value={tagged} maxlength="1000" placeholder={m.cable_vlan_hint()} aria-invalid={!!errors.tagged} aria-describedby="{uid}-vlan" />
					{#if errors.tagged}<p class="problem">{errors.tagged}</p>{/if}
				</div>
			</div>
			<p class="muted" id="{uid}-vlan">{m.cable_vlan_text()}</p>
		</fieldset>
		<div class="pair">
			<div>
				<label for="{uid}-medium">{m.cable_medium()}</label>
				<select id="{uid}-medium" bind:value={medium}><option value="">{m.cable_unknown()}</option>{#each media as x (x)}<option value={x}>{mediumLabel(x)}</option>{/each}</select>
			</div>
			<div>
				<label for="{uid}-speed">{m.cable_speed()}</label>
				<select id="{uid}-speed" bind:value={speed}><option value="0">{m.cable_unknown()}</option>{#each choices as x (x)}<option value={String(x)}>{formatSpeed(x, getLocale())}</option>{/each}</select>
			</div>
		</div>
		<div>
			<label for="{uid}-label">{m.cable_label()}</label>
			<input id="{uid}-label" bind:value={label} maxlength="100" />
			{#if errors.label}<p class="problem">{errors.label}</p>{/if}
		</div>
		<div>
			<label for="{uid}-note">{m.relation_note()}</label>
			<input id="{uid}-note" bind:value={note} maxlength="500" />
			{#if errors.note}<p class="problem">{errors.note}</p>{/if}
		</div>
	{/snippet}
</Dialog>

<style>
	.from { font-weight: 600; overflow-wrap: anywhere; }
	fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
	fieldset > p { margin-top: 4px; font-size: 12.5px; }
	.pair { display: grid; grid-template-columns: 1fr 1fr; align-items: start; gap: 12px; }
</style>
