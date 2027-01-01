<script lang="ts">
	import type { Interface, Port } from '#lib/api/client.ts';
	import { splitList } from '#lib/format.ts';
	import { m } from '#lib/paraglide/messages.js';
	import Icon from './Icon.svelte';

	interface Props {
		kind: 'interfaces' | 'ports';
		label: string;
		interfaces: Interface[];
		ports: Port[];
		errors: Record<string, string>;
	}
	let { kind, label, interfaces = $bindable(), ports = $bindable(), errors }: Props = $props();
	const uid = $props.id();

	const firstError = (prefix: string) => Object.entries(errors).find(([k]) => k.startsWith(prefix))?.[1];
	// Leere Zahlenfelder liefern null; der Server erwartet 0 für "nicht veröffentlicht".
	const toPort = (v: string) => Number.parseInt(v, 10) || 0;
</script>

<fieldset>
	<legend>{label}</legend>
	{#if kind === 'interfaces'}
		{#each interfaces as nic, i (nic)}
			<div class="item">
				<div class="pair">
					<div>
						<label for="{uid}-n{i}">{m.nic_name()}</label>
						<input id="{uid}-n{i}" class="mono" bind:value={nic.name} maxlength="64" autocomplete="off" />
					</div>
					<div>
						<label for="{uid}-m{i}">{m.nic_mac()}</label>
						<input id="{uid}-m{i}" class="mono" bind:value={nic.mac} autocomplete="off" spellcheck="false"
							aria-invalid={!!errors[`interfaces[${i}].mac`]} />
					</div>
				</div>
				<label for="{uid}-a{i}">{m.nic_ips()}</label>
				<input id="{uid}-a{i}" class="mono" value={nic.addresses.join(', ')} autocomplete="off" spellcheck="false"
					onchange={(e) => (nic.addresses = splitList(e.currentTarget.value))}
					aria-invalid={!!firstError(`interfaces[${i}].addresses`)} />
				{#if firstError(`interfaces[${i}]`)}<p class="problem">{firstError(`interfaces[${i}]`)}</p>{/if}
				<button type="button" class="icon drop" onclick={() => interfaces.splice(i, 1)} aria-label={m.nic_remove({ n: i + 1 })}><Icon name="close" /></button>
			</div>
		{/each}
		<button type="button" onclick={() => interfaces.push({ name: '', mac: '', addresses: [] })}><Icon name="plus" />{m.nic_add()}</button>
	{:else}
		{#each ports as port, i (port)}
			<div class="item">
				<div class="pair">
					<div>
						<label for="{uid}-h{i}">{m.port_host()}</label>
						<input id="{uid}-h{i}" class="mono" inputmode="numeric" value={port.hostPort || ''}
							onchange={(e) => (port.hostPort = toPort(e.currentTarget.value))} aria-invalid={!!errors[`ports[${i}].hostPort`]} />
					</div>
					<div>
						<label for="{uid}-t{i}">{m.port_target()}</label>
						<input id="{uid}-t{i}" class="mono" inputmode="numeric" value={port.targetPort || ''}
							onchange={(e) => (port.targetPort = toPort(e.currentTarget.value))} aria-invalid={!!errors[`ports[${i}].targetPort`]} />
					</div>
					<div>
						<label for="{uid}-p{i}">{m.port_proto()}</label>
						<select id="{uid}-p{i}" bind:value={port.proto}><option value="tcp">TCP</option><option value="udp">UDP</option></select>
					</div>
					<div>
						<label for="{uid}-b{i}">{m.port_bind()}</label>
						<input id="{uid}-b{i}" class="mono" bind:value={port.bindIp} autocomplete="off" aria-invalid={!!errors[`ports[${i}].bindIp`]} />
					</div>
				</div>
				{#if firstError(`ports[${i}]`)}<p class="problem">{firstError(`ports[${i}]`)}</p>{/if}
				<button type="button" class="icon drop" onclick={() => ports.splice(i, 1)} aria-label={m.port_remove({ n: i + 1 })}><Icon name="close" /></button>
			</div>
		{/each}
		<button type="button" onclick={() => ports.push({ bindIp: '', hostPort: 0, targetPort: 0, proto: 'tcp' })}><Icon name="plus" />{m.port_add()}</button>
	{/if}
</fieldset>

<style>
	fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
	legend { margin-bottom: 6px; padding: 0; font-weight: 600; }
	.item { position: relative; margin-bottom: 10px; padding: 8px 34px 10px 10px; border: 1px solid var(--line); border-radius: var(--radius); }
	.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 6px 8px; margin-bottom: 6px; }
	.drop { position: absolute; top: 2px; right: 2px; }
</style>
