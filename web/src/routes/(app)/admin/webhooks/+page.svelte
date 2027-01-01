<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Delivery, type Webhook } from '#lib/api/client.ts';
	import AllowHint from '#lib/components/AllowHint.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import SecretBox from '#lib/components/SecretBox.svelte';
	import WebhookDialog from '#lib/components/WebhookDialog.svelte';
	import { formatMoment } from '#lib/format.ts';
	import { deliveryOutcome as outcome, errorText, eventLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let hooks = $state.raw<Webhook[]>([]);
	let events = $state.raw<string[]>([]);
	let deliveries = $state.raw<Delivery[]>([]);
	let shown = $state('');
	let error = $state('');
	let result = $state('');
	let secret = $state('');
	let blocked = $state.raw<Webhook | null>(null);
	let editing = $state.raw<Webhook | 'new' | null>(null);
	let deleting = $state.raw<Webhook | null>(null);
	const kindName = (kind = 'webhook') => ({ ntfy: 'ntfy', gotify: 'Gotify' })[kind] ?? m.webhook();

	async function attempt(action: () => Promise<unknown>) {
		error = result = '';
		try {
			await action();
		} catch (e) {
			error = errorText(e);
		}
	}
	const load = async () => void ({ webhooks: hooks, events } = await api.webhooks());
	onMount(() => void attempt(load));

	async function toggle(w: Webhook) {
		shown = shown === w.id ? '' : w.id;
		if (shown) await attempt(async () => void (deliveries = await api.deliveries(w.id)));
	}
	async function ping(w: Webhook) {
		blocked = null;
		await attempt(async () => {
			const d = await api.pingWebhook(w.id);
			result = `${w.name}: ${outcome(d)}`;
			if (d.error === 'blocked') blocked = w;
			if (shown === w.id) deliveries = await api.deliveries(w.id);
		});
	}
</script>

<div class="head">
	<p class="muted">{m.webhooks_intro()}</p>
	<button class="primary" onclick={() => (editing = 'new')}>{m.webhook_new()}</button>
</div>
{#if secret}<SecretBox label={m.webhook_secret()} value={secret} onclose={() => (secret = '')} />{/if}
{#if error}<p class="alert" role="alert">{error}</p>{/if}
<p role="status">{result}</p>
{#if blocked}<AllowHint addresses={[blocked.url]} />{/if}
{#if hooks.length}
	<ul>
		{#each hooks as w (w.id)}
			<li>
				<div class="row">
					<div><strong>{w.name}</strong> <span class="tag">{kindName(w.kind)}</span>{#if !w.active} <span class="muted">({m.webhook_inactive()})</span>{/if}<br /><span class="mono muted">{w.url}</span></div>
					<div class="actions">
						<button onclick={() => ping(w)}>{m.webhook_ping()}</button>
						<button aria-expanded={shown === w.id} onclick={() => toggle(w)}>{m.deliveries()}</button>
						<button onclick={() => (editing = w)}>{m.edit()}</button>
						<button class="danger" onclick={() => (deleting = w)}>{m.delete()}</button>
					</div>
				</div>
				{#if shown === w.id}
					{#if deliveries.length}
						<table>
							<thead><tr><th>{m.when()}</th><th>{m.event()}</th><th>{m.outcome()}</th><th>{m.attempts()}</th></tr></thead>
							<tbody>{#each deliveries as d (d.id)}<tr><td>{formatMoment(d.createdAt, getLocale())}</td><td>{eventLabel(d.event)}</td><td>{outcome(d)}</td><td>{d.attempts}</td></tr>{/each}</tbody>
						</table>
					{:else}<p class="muted">{m.deliveries_none()}</p>{/if}
				{/if}
			</li>
		{/each}
	</ul>
{:else}<p class="muted">{m.webhooks_none()}</p>{/if}

{#if editing}
	<WebhookDialog webhook={editing === 'new' ? undefined : editing} {events} onclose={() => (editing = null)}
		onsaved={async (w) => { secret = w.secret ?? secret; await load(); }} />
{/if}
{#if deleting}
	{const current = $derived(deleting)}
	<Dialog title={m.delete_title({ title: current.name })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeWebhook(current.id); await load(); }}>
		{#snippet children()}<p>{m.webhook_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.head { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 12px; }
	ul { border-top: 1px solid var(--line); }
	li { padding: 8px 4px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	.row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 14px; }
	table { width: 100%; margin-top: 8px; border-collapse: collapse; font-size: 13px; }
	th, td { padding: 4px 8px 4px 0; border-top: 1px solid var(--line); text-align: left; }
	th { color: var(--muted); font-weight: 400; }
</style>
