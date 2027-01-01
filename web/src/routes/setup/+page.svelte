<script lang="ts">
	import { goto } from '$app/navigation';
	import { api } from '#lib/api/client.ts';
	import AuthCard from '#lib/components/AuthCard.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { errorText, fieldErrors } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';

	const form = $state({ token: '', username: '', displayName: '', password: '' });
	let error = $state('');
	let fields = $state.raw<Record<string, string>>({});
	let busy = $state(false);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		fields = {};
		try {
			await api.setup(form);
			await goto('/', { replaceState: true });
		} catch (e) {
			error = errorText(e);
			fields = fieldErrors(e);
		} finally {
			busy = false;
		}
	}
</script>

<AuthCard title={m.setup_title()}>
	<form class="stack" onsubmit={submit} novalidate>
		<p>{m.setup_text()}<br /><code>docker compose logs racklore</code></p>
		<TextField label={m.setup_token()} bind:value={form.token} class="mono" autocomplete="off" spellcheck="false" />
		<TextField label={m.username()} bind:value={form.username} autocomplete="username" autocapitalize="none" error={fields.username} />
		<TextField label={m.display_name()} bind:value={form.displayName} autocomplete="name" error={fields.displayName} />
		<TextField label={m.password()} bind:value={form.password} type="password" autocomplete="new-password" hint={m.password_hint()} error={fields.password} />
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<button class="primary" disabled={busy}>{m.setup_submit()}</button>
	</form>
</AuthCard>
