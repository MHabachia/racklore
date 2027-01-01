<script lang="ts">
	import { api, type Network } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import { ApiError } from '#lib/api/client.ts';
	import Dialog from './Dialog.svelte';

	let { network, suggestion, onclose, onchanged }: { network: Network; suggestion: string; onclose: () => void; onchanged: () => unknown } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	let ip = $state(suggestion);
	let purpose = $state('');
	async function submit() {
		// Eine leere Adresse träfe einen anderen Pfad der API.
		if (!ip.trim()) throw new ApiError(422, 'validation', { ip: 'required' });
		await api.reserve(network.entry.id, ip.trim(), purpose);
		workspace.notice = m.reserve_done({ ip: ip.trim() });
		await onchanged();
	}
</script>

<Dialog title={m.reserve()} submit={m.reserve_submit()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		<p class="muted">{network.entry.title}</p>
		<div>
			<label for="{uid}-ip">{m.reserve_ip()}</label>
			<input id="{uid}-ip" class="mono" bind:value={ip} maxlength="64" aria-invalid={!!errors.ip} />
			{#if errors.ip}<p class="problem">{errors.ip}</p>{/if}
		</div>
		<div>
			<label for="{uid}-purpose">{m.reserve_purpose()}</label>
			<input id="{uid}-purpose" bind:value={purpose} maxlength="200" aria-invalid={!!errors.purpose} />
			{#if errors.purpose}<p class="problem">{errors.purpose}</p>{/if}
		</div>
	{/snippet}
</Dialog>
