<script lang="ts">
	import { api, type Source, type SourceInput, type SourceTrial } from '#lib/api/client.ts';
	import { formatMoment } from '#lib/format.ts';
	import { errorText, fieldErrors, sourceError, sourceHint, sourceKinds } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import AllowHint from './AllowHint.svelte';
	import Dialog from './Dialog.svelte';
	import TextField from './TextField.svelte';

	let { source, onclose, onsaved }: { source?: Source; onclose: () => void; onsaved: (s: Source) => void } = $props();
	const uid = $props.id();
	const kinds = Object.entries(sourceKinds) as [Source['kind'], string][];
	/** Beschriftungen, die von der Art abhängen. Proxmox hat für die Adressen ein eigenes Feld. */
	const texts: Record<Source['kind'], { url: string; token: string; tokenHint: string; kept: string; user?: string; userHint?: string }> = {
		proxmox: { url: '', token: m.source_token_proxmox(), tokenHint: m.source_token_proxmox_hint(), kept: m.token_kept() },
		unifi: { url: m.source_url_unifi_hint(), token: m.source_token_unifi(), tokenHint: m.source_token_unifi_hint(), kept: m.token_kept() },
		docker: { url: m.source_url_docker_hint(), token: '', tokenHint: '', kept: '' },
		opnsense: { url: m.source_url_opnsense_hint(), token: m.source_token_opnsense(), tokenHint: m.source_token_opnsense_hint(), kept: m.source_secret_kept(), user: m.source_user_opnsense(), userHint: m.source_user_opnsense_hint() },
		fritzbox: { url: m.source_url_fritzbox_hint(), token: m.password(), tokenHint: '', kept: m.source_password_kept(), user: m.source_user_fritzbox(), userHint: m.source_user_fritzbox_hint() }
	};
	// svelte-ignore state_referenced_locally
	let form = $state({
		kind: source?.kind ?? ('proxmox' as Source['kind']), name: source?.name ?? '', urls: source?.urls.join('\n') ?? '', fingerprints: [...(source?.fingerprints ?? [])],
		site: source?.site ?? '', clients: source?.clients || ('wired' as const), address: source?.address ?? '', user: source?.user ?? '', dhcp: source?.dhcp ?? ('' as const), interval: source?.interval ?? 900
	});
	let token = $state('');
	let trial = $state.raw<SourceTrial | null>(null);
	let failed = $state('');
	let trying = $state(false);
	let problems = $state.raw<Record<string, string>>({});

	const text = $derived(texts[form.kind]);
	const minutes = $derived([...new Set([300, 900, 3600, 21600, 86400, form.interval])].filter(Boolean).sort((a, b) => a - b));
	const every = (s: number) => (s < 3600 ? m.source_every_minutes({ count: s / 60 }) : s === 3600 ? m.source_every_hour() : m.source_every_hours({ count: s / 3600 }));

	function input(): SourceInput {
		const { urls, site, clients, address, user, dhcp, ...rest } = $state.snapshot(form);
		return {
			...rest,
			name: rest.name.trim() || sourceKinds[rest.kind],
			urls: urls.split('\n').map((u) => u.trim()).filter(Boolean),
			...(rest.kind === 'unifi' ? { site } : {}),
			...(rest.kind === 'unifi' || rest.kind === 'fritzbox' ? { clients } : {}),
			...(texts[rest.kind].user ? { user } : {}),
			...(rest.kind === 'opnsense' && dhcp ? { dhcp } : {}),
			...(rest.kind === 'docker' ? { address } : token ? { token } : {})
		};
	}
	async function attempt() {
		trying = true;
		trial = null;
		failed = '';
		problems = {};
		try {
			trial = await api.trySource({ ...input(), ...(source ? { id: source.id } : {}) });
		} catch (e) {
			problems = fieldErrors(e);
			failed = errorText(e);
		} finally {
			trying = false;
		}
	}
	async function trust(fingerprint: string) {
		form.fingerprints.push(fingerprint);
		await attempt();
	}
	const pairs = (hex: string) => hex.toUpperCase().match(/../g)?.join(':') ?? hex;
	async function submit() {
		problems = {};
		onsaved(await api.saveSource(source?.id ?? '', input()));
	}
</script>

<Dialog title={source?.name ?? m.sources_setup()} submit={m.save()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		{const bad = $derived({ ...problems, ...errors })}
		{#if !source}
			<fieldset>
				<legend class="label">{m.source_kind()}</legend>
				{#each kinds as [value, label] (value)}<label class="check"><input type="radio" {value} bind:group={form.kind} onchange={() => { trial = null; form.fingerprints = []; }} />{label}</label>{/each}
			</fieldset>
		{/if}
		<TextField label={m.name()} bind:value={form.name} maxlength={100} placeholder={sourceKinds[form.kind]} error={bad.name} />
		{#if form.kind === 'proxmox'}
			<div>
				<label for="{uid}-urls">{m.source_urls()}</label>
				<textarea id="{uid}-urls" class="mono" rows="2" bind:value={form.urls} spellcheck="false" aria-invalid={!!bad.urls} aria-describedby="{uid}-urls-note"></textarea>
				<p id="{uid}-urls-note" class={bad.urls ? 'problem' : 'hint muted'}>{bad.urls ?? `${m.source_urls_hint()} ${m.source_allow_hint()}`}</p>
			</div>
		{:else}
			<TextField label={m.address()} bind:value={form.urls} type="url" class="mono" error={bad.urls}
				hint="{text.url} {m.source_allow_hint()}" />
		{/if}
		{#if form.kind === 'docker'}
			<TextField label={m.source_address()} bind:value={form.address} class="mono" maxlength={64} hint={m.source_address_hint()} error={bad.address} />
		{:else}
			{#if text.user}<TextField label={text.user} bind:value={form.user} autocomplete="off" class="mono" maxlength={200} hint={text.userHint} error={bad.user} />{/if}
			<TextField label={text.token} bind:value={token} type="password" autocomplete="off" class="mono" maxlength={500} error={bad.token}
				hint={source?.hasToken ? text.kept : text.tokenHint} />
		{/if}
		{#if form.kind === 'unifi' || form.kind === 'fritzbox'}
			<div>
				<label for="{uid}-clients">{m.source_clients()}</label>
				<select id="{uid}-clients" bind:value={form.clients}>
					<option value="wired">{m.source_clients_wired()}</option><option value="all">{m.source_clients_all()}</option><option value="none">{m.source_clients_none()}</option>
				</select>
			</div>
		{/if}
		{#if form.kind === 'opnsense'}
			<div>
				<label for="{uid}-dhcp">{m.source_dhcp()}</label>
				<select id="{uid}-dhcp" bind:value={form.dhcp} aria-describedby="{uid}-dhcp-note">
					<option value="">{m.source_dhcp_none()}</option><option value="dnsmasq">Dnsmasq</option><option value="kea">Kea</option>
				</select>
				<p id="{uid}-dhcp-note" class="hint muted">{m.source_dhcp_hint()}</p>
			</div>
		{/if}
		{#if form.kind === 'unifi'}
			<TextField label={m.source_site()} bind:value={form.site} maxlength={200} hint={m.source_site_hint()} error={bad.site} />
		{/if}
		<div>
			<label for="{uid}-every">{m.source_interval()}</label>
			<select id="{uid}-every" bind:value={form.interval}>{#each minutes as s (s)}<option value={s}>{every(s)}</option>{/each}<option value={0}>{m.source_manual()}</option></select>
		</div>
		{#if form.fingerprints.length}
			<p class="muted trusted">{m.source_cert_trusted({ count: form.fingerprints.length })}<button type="button" class="quiet" onclick={() => (form.fingerprints = [])}>{m.source_cert_forget()}</button></p>
		{/if}
		<div class="actions"><button type="button" onclick={attempt} disabled={trying}>{trying ? `${m.source_trying()} …` : m.source_try()}</button></div>
		<div role="status">
			{#if failed}<p class="alert">{failed}</p>
			{:else if trial?.certificates.length}
				<p>{m.source_cert_title()}</p>
				{#each trial.certificates as c (c.fingerprint)}
					<div class="cert">
						<strong class="mono">{c.url}</strong>
						<span class="mono">{pairs(c.fingerprint)}</span>
						<span class="muted">{c.subject}, {m.source_cert_until({ when: formatMoment(c.notAfter, getLocale()) })}</span>
						<div><button type="button" onclick={() => trust(c.fingerprint)}>{m.source_cert_trust()}</button></div>
					</div>
				{/each}
			{:else if trial?.error}<p class="alert">{sourceError(trial.error)}</p>{#if trial.error === 'blocked'}<AllowHint addresses={input().urls} />{/if}
			{:else if trial}
				<p>{trial.version ? m.source_try_ok({ count: trial.count, version: trial.version }) : m.source_try_ok_plain({ count: trial.count })}</p>
				{#each trial.hints as h (h.code)}<p class="muted">{sourceHint(h.code, h.count)}</p>{/each}
			{/if}
		</div>
	{/snippet}
</Dialog>

<style>
	fieldset { display: flex; flex-wrap: wrap; gap: 0 18px; margin: 0; padding: 0; border: 0; }
	.check { display: flex; align-items: center; gap: 8px; min-height: 26px; margin: 0; color: var(--text); font-size: 13.5px; }
	.hint { margin-top: 3px; font-size: 12.5px; }
	.trusted { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 12px; font-size: 13.5px; }
	.cert { display: grid; gap: 4px; margin-top: 10px; padding: 10px 12px; border-radius: var(--radius); background: var(--bg); font-size: 13px; overflow-wrap: anywhere; }
</style>
