<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, type Provider, type Providers, type Token } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import SecretBox from '#lib/components/SecretBox.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { dayFromNow, endOfDay, formatMoment, formatRelative } from '#lib/format.ts';
	import { errorText, fieldErrors } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	const failed = page.url.searchParams.get('error');
	let error = $state(failed ? errorText(new ApiError(0, failed)) : '');
	let current = $state('');
	let next = $state('');
	let revoke = $state(false);
	let passwordError = $state('');
	let fields = $state.raw<Record<string, string>>({});
	let busy = $state(false);

	let mfa = $state.raw({ enabled: false, recovery: 0 });
	let setup = $state.raw<{ secret: string; qr: string } | null>(null);
	let tokens = $state.raw<Token[]>([]);
	let providers = $state.raw<Providers>({ oidc: '', saml: '', ldap: false });
	let linked = $state.raw<string[]>([]);
	let secret = $state.raw<{ label: string; value: string } | null>(null);
	let dialog = $state<'mfa' | 'mfa-off' | 'confirm' | 'token' | 'ldap' | null>(null);
	let password = $state('');
	let code = $state('');
	let token = $state({ name: '', readOnly: true, expires: '' });
	let ldap = $state({ username: '', password: '' });

	const local = $derived(workspace.user?.local ?? false);
	const available = $derived(
		([['oidc', providers.oidc], ['saml', providers.saml], ['ldap', providers.ldap ? 'LDAP' : '']] as [Provider, string][]).filter(([p, name]) => name || linked.includes(p))
	);

	async function load() {
		try {
			[mfa, tokens, providers, linked] = await Promise.all([api.mfa(), api.tokens(), api.providers(), api.identities()]);
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	async function attempt(action: () => Promise<unknown>) {
		error = '';
		try {
			await action();
			await load();
		} catch (e) {
			error = errorText(e);
		}
	}

	async function changePassword(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		passwordError = '';
		fields = {};
		try {
			await api.changePassword(current, next, revoke);
			current = next = '';
			workspace.notice = revoke ? m.password_changed_tokens() : m.password_changed();
			if (revoke) await load();
			revoke = false;
		} catch (e) {
			passwordError = errorText(e);
			fields = fieldErrors(e);
		} finally {
			busy = false;
		}
	}

	function open(kind: typeof dialog) {
		password = code = '';
		token = { name: '', readOnly: true, expires: dayFromNow(90) };
		ldap = { username: workspace.user?.username ?? '', password: '' };
		dialog = kind;
	}
	const link = (p: Provider) => (p === 'ldap' ? open('ldap') : void attempt(async () => location.assign(await api.linkIdentity(p))));
</script>

<svelte:head><title>{m.account()} – Racklore</title></svelte:head>

<div class="page">
	<h1>{workspace.user?.displayName}</h1>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	{#if secret}<SecretBox label={secret.label} value={secret.value} onclose={() => (secret = null)} />{/if}

	{#if local}
		<section>
			<form class="stack narrow" onsubmit={changePassword} novalidate>
				<h2>{m.password_change()}</h2>
				<input class="visually-hidden" autocomplete="username" value={workspace.user?.username} readonly tabindex="-1" aria-hidden="true" />
				<TextField label={m.password_current()} type="password" autocomplete="current-password" bind:value={current} error={fields.current} />
				<TextField label={m.password_new()} type="password" autocomplete="new-password" bind:value={next} hint={m.password_hint()} error={fields.next} />
				{#if tokens.length}<label class="check"><input type="checkbox" bind:checked={revoke} />{m.password_revoke()}</label>{/if}
				{#if passwordError}<p class="alert" role="alert">{passwordError}</p>{/if}
				<div><button class="primary" disabled={busy}>{m.password_change()}</button></div>
			</form>
		</section>
		<section class="stack">
			<h2>{m.mfa_title()}</h2>
			<p class="muted">{mfa.enabled ? m.mfa_on({ count: mfa.recovery }) : m.mfa_off()}</p>
			{#if setup}
				<div class="setup">
					<img src={setup.qr} alt={m.mfa_qr()} width="200" height="200" />
					<div class="stack">
						<p>{m.mfa_scan()}</p>
						<p class="mono secret">{setup.secret}</p>
						<div class="actions"><button class="primary" onclick={() => open('confirm')}>{m.mfa_enter_code()}</button><button onclick={() => (setup = null)}>{m.cancel()}</button></div>
					</div>
				</div>
			{:else}
				<div>{#if mfa.enabled}<button class="danger" onclick={() => open('mfa-off')}>{m.mfa_disable()}</button>{:else}<button onclick={() => open('mfa')}>{m.mfa_enable()}</button>{/if}</div>
			{/if}
		</section>
	{/if}

	{#if available.length}
		<section>
			<h2>{m.identities()}</h2>
			<ul>
				{#each available as [p, name] (p)}
					<li><strong>{name || p.toUpperCase()}</strong><span class="muted">{linked.includes(p) ? m.identity_linked() : m.identity_unlinked()}</span>
						{#if linked.includes(p)}<button onclick={() => attempt(() => api.unlinkIdentity(p))}>{m.identity_unlink()}</button>{:else}<button onclick={() => link(p)}>{m.identity_link()}</button>{/if}</li>
				{/each}
			</ul>
		</section>
	{/if}

	<section>
		<div class="head"><h2>{m.tokens()}</h2><button onclick={() => open('token')}>{m.token_new()}</button></div>
		<p class="muted">{m.tokens_text()} <a href="/api-docs">{m.api_docs()}</a></p>
		{#if tokens.length}
			<ul>
				{#each tokens as t (t.id)}
					<li><strong>{t.name}</strong>
						<span class="muted">{[t.readOnly ? m.token_read_only() : m.token_full(), t.expiresAt ? m.token_until({ when: formatMoment(t.expiresAt, getLocale()) }) : m.token_forever(), t.lastUsed ? m.token_used({ when: formatRelative(t.lastUsed, getLocale()) }) : m.token_unused()].join(', ')}</span>
						<button class="danger" onclick={() => confirm(m.token_delete_confirm({ name: t.name })) && attempt(() => api.removeToken(t.id))}>{m.delete()}</button></li>
				{/each}
			</ul>
		{/if}
	</section>
</div>

{#if dialog === 'mfa'}
	<Dialog title={m.mfa_enable()} submit={m.next()} onclose={() => dialog === 'mfa' && (dialog = null)} onsubmit={async () => { setup = await api.beginMFA(password); }}>
		{#snippet children(errors)}<TextField label={m.password_current()} type="password" bind:value={password} autocomplete="current-password" error={errors.password ?? errors.current} />{/snippet}
	</Dialog>
{:else if dialog === 'confirm'}
	<Dialog title={m.mfa_enter_code()} submit={m.mfa_enable()} onclose={() => (dialog = null)}
		onsubmit={async () => { secret = { label: m.mfa_recovery(), value: (await api.confirmMFA(code)).join('\n') }; setup = null; await load(); }}>
		{#snippet children(errors)}<TextField label={m.mfa_code()} class="mono" bind:value={code} autocomplete="one-time-code" inputmode="numeric" error={errors.code} />{/snippet}
	</Dialog>
{:else if dialog === 'mfa-off'}
	<Dialog title={m.mfa_disable()} submit={m.mfa_disable()} danger onclose={() => (dialog = null)} onsubmit={async () => { await api.disableMFA(password); await load(); }}>
		{#snippet children(errors)}<p>{m.mfa_disable_text()}</p><TextField label={m.password_current()} type="password" bind:value={password} autocomplete="current-password" error={errors.password ?? errors.current} />{/snippet}
	</Dialog>
{:else if dialog === 'token'}
	<Dialog title={m.token_new()} submit={m.token_create()} onclose={() => (dialog = null)}
		onsubmit={async () => {
			const t = await api.createToken({ name: token.name, readOnly: token.readOnly, ...(token.expires ? { expiresAt: endOfDay(token.expires) } : {}) });
			secret = { label: t.name, value: t.token ?? '' };
			await load();
		}}>
		{#snippet children(errors)}
			<TextField label={m.name()} bind:value={token.name} hint={m.token_name_hint()} error={errors.name} />
			<TextField label={m.expires()} type="date" bind:value={token.expires} min={dayFromNow(0)} hint={m.token_expires_hint()} error={errors.expiresAt} />
			<label class="check"><input type="checkbox" bind:checked={token.readOnly} />{m.token_read_only()}</label>
		{/snippet}
	</Dialog>
{:else if dialog === 'ldap'}
	<Dialog title="LDAP" submit={m.identity_link()} onclose={() => (dialog = null)} onsubmit={async () => { await api.linkLDAP(ldap.username, ldap.password); await load(); }}>
		{#snippet children()}
			<TextField label={m.username()} bind:value={ldap.username} autocomplete="off" autocapitalize="none" />
			<TextField label={m.password()} type="password" bind:value={ldap.password} autocomplete="off" />
		{/snippet}
	</Dialog>
{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 8px; }
	section { padding: 18px 0; border-top: 1px solid var(--line); }
	.narrow { max-width: 380px; }
	.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 4px; }
	ul { margin-top: 8px; border-top: 1px solid var(--line); }
	li { display: grid; grid-template-columns: minmax(0, 170px) minmax(0, 1fr) auto; align-items: center; gap: 12px; min-height: 42px; padding: 5px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	.setup { display: flex; flex-wrap: wrap; gap: 18px; }
	.setup img { border: 8px solid #fff; image-rendering: pixelated; }
	.setup .stack { flex: 1 1 260px; align-content: start; }
	.secret { overflow-wrap: anywhere; user-select: all; }
	.check { display: flex; align-items: center; gap: 8px; color: var(--text); font-size: 14px; }
	section a { color: var(--accent); }
	@container main (width < 560px) { li { grid-template-columns: minmax(0, 1fr); } }
</style>
