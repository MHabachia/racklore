<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, type Backups, type FirstSteps, type Source, type Webhook } from '#lib/api/client.ts';
	import { formatMoment } from '#lib/format.ts';
	import { deliveryOutcome, errorText, sourceError } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import AllowHint from './AllowHint.svelte';
	import Icon from './Icon.svelte';
	import NodeDialogs, { type Action } from './NodeDialogs.svelte';
	import SecretBox from './SecretBox.svelte';
	import SourceDialog from './SourceDialog.svelte';
	import WebhookDialog from './WebhookDialog.svelte';

	let { steps }: { steps: FirstSteps } = $props();
	let backups = $state.raw<Backups | null>(null);
	let events = $state.raw<string[] | null>(null); // geladen heißt: Der Dialog ist offen
	let connecting = $state(false);
	let action = $state.raw<Action | null>(null);
	let reading = $state('');
	let failed = $state.raw<Source | null>(null);
	let delivery = $state('');
	let blocked = $state('');
	let secret = $state('');
	let left = false;

	const filled = $derived(steps.source || steps.entries);
	const list = $derived([!!steps.outboundAllow.length, filled, steps.network, steps.backup, steps.channel]);
	const done = $derived(list.filter(Boolean).length);

	async function attempt(run: () => Promise<unknown>) {
		try {
			await run();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	onMount(() => void attempt(async () => (backups = await api.backups())));
	onDestroy(() => (left = true));

	/** Erst mit einem Ergebnis lohnt der Wechsel zu „Gefunden“. */
	async function read(source: Source) {
		failed = null;
		reading = source.name;
		await attempt(async () => {
			await api.scanSource(source.id);
			let now: Source | undefined;
			do {
				await new Promise((next) => setTimeout(next, 1000));
				now = (await api.sources()).find((s) => s.id === source.id);
			} while (now?.running && !left);
			await Promise.all([workspace.refreshFinds(), workspace.refreshSteps()]);
			if (left || !now) return;
			if (now.error) failed = now;
			else await goto('/found');
		});
		reading = '';
	}
	async function added(w: Webhook) {
		secret = w.secret ?? '';
		delivery = blocked = '';
		await workspace.refreshSteps();
		if (w.active) void attempt(async () => {
			const d = await api.pingWebhook(w.id);
			delivery = m.steps_channel_tested({ result: deliveryOutcome(d) });
			if (d.error === 'blocked') blocked = w.url;
		});
	}
	const hide = () => attempt(async () => { await workspace.showSteps(false); workspace.notice = m.steps_hidden(); });
</script>

{#snippet step(index: number, title: string, body: import('svelte').Snippet)}
	<li class={{ done: list[index] }}>
		<span class="mark">{#if list[index]}<Icon name="check" size={16} />{/if}</span>
		<div>
			<h3>{title}<span class="visually-hidden"> – {list[index] ? m.steps_done() : m.steps_open()}</span></h3>
			{@render body()}
		</div>
	</li>
{/snippet}

<section class="card" aria-labelledby="first-steps">
	<div class="head">
		<div><h2 id="first-steps">{m.steps_title()}</h2><p class="muted">{m.steps_progress({ done, count: list.length })}</p></div>
		<button class="quiet" onclick={hide}>{m.steps_hide()}</button>
	</div>
	<ol>
		{#snippet allow()}
			{#if steps.outboundAllow.length}<p class="muted">{m.steps_allow_done()} <span class="mono">{steps.outboundAllow.join(', ')}</span></p>
			{:else}<p class="muted">{m.steps_allow_text()}</p><AllowHint addresses={[location.hostname]} />{/if}
		{/snippet}
		{@render step(0, m.steps_allow(), allow)}

		{#snippet fill()}
			<p class="muted">{m.steps_fill_text()}</p>
			<div class="buttons">
				{#if steps.source}<a class="button" href="/found">{m.found()}</a>{:else}<button onclick={() => (connecting = true)} disabled={!!reading}>{m.steps_fill_source()}</button>{/if}
				{#if !filled}
					<button onclick={() => (action = { kind: 'entry', parentId: '' })}>{m.steps_fill_entry()}</button>
					<a class="button" href="/transfer">{m.transfer()}</a>
				{/if}
			</div>
			<div role="status">
				{#if reading}<p>{m.steps_fill_reading({ name: reading })} …</p>{/if}
				{#if failed}<p class="alert">{m.source_state_failed({ reason: sourceError(failed.error) })} <a href="/admin/sources">{m.steps_fill_sources()}</a></p>{/if}
			</div>
			{#if failed?.error === 'blocked'}<AllowHint addresses={failed.urls} />{/if}
		{/snippet}
		{@render step(1, m.steps_fill(), fill)}

		{#snippet network()}
			<p class="muted">{m.steps_network_text()}</p>
			{#if !steps.network}<div class="buttons"><button onclick={() => (action = { kind: 'entry', parentId: '', typeId: 'network' })}>{m.steps_network_new()}</button></div>{/if}
		{/snippet}
		{@render step(2, m.steps_network(), network)}

		{#snippet backup()}
			<p class="muted">
				{#if backups?.backups[0]}{m.backup_last({ when: formatMoment(backups.backups[0].at, getLocale()) })}{:else if backups}{m.backup_none()}{/if}
				{#if backups}<br />{m.backup_dir()} <span class="mono">{backups.dir}</span>{/if}
			</p>
			{#if steps.sameDevice}<p>{m.backup_same_device()}</p>{/if}
			<div class="buttons"><a class="button" href="/admin/backups">{m.steps_backup_open()}</a></div>
		{/snippet}
		{@render step(3, m.steps_backup(), backup)}

		{#snippet channel()}
			<p class="muted">{m.steps_channel_text()}</p>
			{#if !steps.channel}<div class="buttons"><button onclick={() => attempt(async () => (events = (await api.webhooks()).events))}>{m.webhook_new()}</button></div>{/if}
			<p role="status">{delivery}</p>
			{#if blocked}<AllowHint addresses={[blocked]} />{/if}
			{#if secret}<SecretBox label={m.webhook_secret()} value={secret} onclose={() => (secret = '')} />{/if}
		{/snippet}
		{@render step(4, m.steps_channel(), channel)}
	</ol>
</section>

{#if connecting}<SourceDialog onclose={() => (connecting = false)} onsaved={(s) => void read(s)} />{/if}
{#if events}<WebhookDialog {events} onclose={() => (events = null)} onsaved={added} />{/if}
{#if action}<NodeDialogs {action} onclose={() => (action = null)} />{/if}

<style>
	section { max-width: 860px; margin-bottom: 18px; }
	.head { display: flex; align-items: start; justify-content: space-between; gap: 12px; }
	ol { display: grid; margin: 8px 0 0; padding: 0; list-style: none; }
	li { display: grid; grid-template-columns: 24px minmax(0, 1fr); gap: 12px; padding: 14px 0; border-top: 1px solid var(--line); }
	li p { max-width: 72ch; }
	h3 { font-size: 14.5px; }
	.mark { display: grid; place-items: center; width: 22px; height: 22px; border: 1.5px solid var(--muted); border-radius: 50%; }
	.done .mark { border-color: var(--ok); color: var(--ok); }
	.buttons { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
	.mono { overflow-wrap: anywhere; }
</style>
