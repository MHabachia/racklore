<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, type Provider, type Providers } from '#lib/api/client.ts';
	import AuthCard from '#lib/components/AuthCard.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';

	const failed = page.url.searchParams.get('error');
	let username = $state('');
	let password = $state('');
	let code = $state('');
	let challenge = $state('');
	let providers = $state.raw<Providers | null>(null);
	let error = $state(failed ? errorText(new ApiError(0, failed)) : '');
	let busy = $state(false);

	// Nur Pfade dieser Anwendung, sonst könnte ein präparierter Link nach außen führen.
	function target(): string {
		const next = new URL(page.url.searchParams.get('next') ?? '/', location.origin);
		return next.origin === location.origin ? next.href : '/';
	}

	onMount(async () => {
		try {
			providers = await api.providers();
		} catch (e) {
			error ||= errorText(e);
		}
	});

	async function attempt(action: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await action();
		} catch (e) {
			error = errorText(e);
			password = code = '';
			if (e instanceof ApiError && e.code === 'challenge_expired') challenge = '';
		} finally {
			busy = false;
		}
	}
	const submit = (event: SubmitEvent) => {
		event.preventDefault();
		void attempt(async () => {
			const r = challenge ? await api.completeLogin(challenge, code) : await api.login(username, password);
			if (r.challenge) challenge = r.challenge;
			else await goto(target(), { replaceState: true });
		});
	};
	const external = (provider: Provider) =>
		attempt(async () => {
			const next = new URL(target());
			location.assign(await api.startLogin(provider, next.pathname + next.search));
		});
</script>

<AuthCard title={challenge ? m.mfa_title() : m.login_title()}>
	<form class="stack" onsubmit={submit}>
		{#if challenge}
			<!-- svelte-ignore a11y_autofocus -->
			<TextField label={m.mfa_code()} bind:value={code} class="mono" autocomplete="one-time-code" autocapitalize="none" spellcheck="false" hint={m.mfa_code_hint()} required autofocus />
		{:else}
			<!-- svelte-ignore a11y_autofocus -->
			<TextField label={m.username()} bind:value={username} autocomplete="username" autocapitalize="none" required autofocus />
			<TextField label={m.password()} bind:value={password} type="password" autocomplete="current-password" required />
		{/if}
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<button class="primary" disabled={busy}>{m.login_title()}</button>
		{#if challenge}<button type="button" onclick={() => { challenge = code = error = ''; }}>{m.cancel()}</button>
		{:else}
			{#if providers?.oidc}<button type="button" disabled={busy} onclick={() => external('oidc')}>{m.login_with({ name: providers.oidc })}</button>{/if}
			{#if providers?.saml}<button type="button" disabled={busy} onclick={() => external('saml')}>{m.login_with({ name: providers.saml })}</button>{/if}
		{/if}
	</form>
</AuthCard>
