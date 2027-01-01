<script lang="ts">
	import { api, type Webhook, type WebhookInput } from '#lib/api/client.ts';
	import { eventLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Dialog from './Dialog.svelte';
	import TextField from './TextField.svelte';

	let { webhook, events, onclose, onsaved }: { webhook?: Webhook; events: string[]; onclose: () => void; onsaved: (w: Webhook) => Promise<void> } = $props();
	const uid = $props.id();
	/** Auf dem Handy soll nur klingeln, was dringend ist. */
	const URGENT = ['check.down', 'check.up', 'check.certificate', 'backup.failed'];
	const kinds = [['ntfy', 'ntfy'], ['gotify', 'Gotify'], ['webhook', m.webhook()]] as const;
	// svelte-ignore state_referenced_locally
	let form = $state<WebhookInput>(
		webhook
			? { name: webhook.name, url: webhook.url, events: [...webhook.events], active: webhook.active, kind: webhook.kind, lang: webhook.lang }
			: { name: '', url: '', events: [...URGENT], active: true, kind: 'ntfy', lang: getLocale() }
	);
	let token = $state('');
	let dropToken = $state(false);
	const push = $derived(form.kind !== 'webhook');

	async function save() {
		const input = $state.snapshot(form);
		if (push && token) input.token = token;
		else if (push && dropToken) input.token = '';
		await onsaved(await api.saveWebhook(webhook?.id ?? '', input));
	}
</script>

<Dialog title={webhook?.name ?? m.webhook_new()} submit={m.save()} {onclose} onsubmit={save}>
	{#snippet children(errors)}
		{#if !webhook}
			<fieldset class="kinds">
				<legend class="label">{m.push_kind()}</legend>
				{#each kinds as [value, label] (value)}<label class="check"><input type="radio" {value} bind:group={form.kind} onchange={() => (form.events = value === 'webhook' ? [] : [...URGENT])} />{label}</label>{/each}
			</fieldset>
		{/if}
		<TextField label={m.name()} bind:value={form.name} maxlength={100} error={errors.name} />
		<TextField label={m.address()} bind:value={form.url} type="url" class="mono" placeholder={{ ntfy: 'https://ntfy.example.org/thema', gotify: 'https://gotify.example.org', webhook: '' }[form.kind ?? 'webhook']} hint={form.kind === 'ntfy' ? `${m.ntfy_url_hint()} ${m.webhook_url_hint()}` : m.webhook_url_hint()} error={errors.url} />
		{#if form.kind === 'ntfy' && /^https?:\/\/ntfy\.sh\//i.test(form.url)}<p class="alert">{m.ntfy_public()}</p>{/if}
		{#if push}
			<TextField label={form.kind === 'gotify' ? m.gotify_token() : m.ntfy_token()} bind:value={token} type="password" autocomplete="off" class="mono" maxlength={500} error={errors.token}
				hint={webhook?.hasToken ? m.token_kept() : form.kind === 'gotify' ? m.gotify_token_hint() : ''} />
			{#if webhook?.hasToken && form.kind === 'ntfy' && !token}<label class="check"><input type="checkbox" bind:checked={dropToken} />{m.token_drop()}</label>{/if}
			<div>
				<label for="{uid}-lang">{m.push_lang()}</label>
				<select id="{uid}-lang" bind:value={form.lang}><option value="de">Deutsch</option><option value="en">English</option></select>
			</div>
		{/if}
		<fieldset>
			<legend class="label">{m.webhook_events()}</legend>
			{#each events as e (e)}<label class="check"><input type="checkbox" value={e} bind:group={form.events} />{eventLabel(e)}</label>{/each}
		</fieldset>
		<label class="check"><input type="checkbox" bind:checked={form.active} />{m.webhook_active()}</label>
	{/snippet}
</Dialog>

<style>
	.kinds { display: flex; flex-wrap: wrap; gap: 0 18px; }
	fieldset:not(.kinds) { columns: 2; }
	fieldset { margin: 0; padding: 0; border: 0; }
	.check { display: flex; align-items: center; gap: 8px; min-height: 26px; margin: 0; color: var(--text); font-size: 13.5px; }
</style>
