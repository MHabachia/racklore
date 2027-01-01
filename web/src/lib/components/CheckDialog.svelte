<script lang="ts">
	import { api, type CheckConfig, type Entry } from '#lib/api/client.ts';
	import { checkError, errorText, fieldErrors } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import AllowHint from './AllowHint.svelte';
	import Dialog from './Dialog.svelte';
	import TextField from './TextField.svelte';

	let { entry, onclose }: { entry: Entry; onclose: () => void } = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	const existing = workspace.checks.get(entry.id)?.config;
	let form = $state<CheckConfig>(existing ? { ...existing } : suggest());
	let tried = $state('');
	let blocked = $state('');
	let trying = $state(false);
	let problems = $state.raw<Record<string, string>>({});

	/** Was der Eintrag schon über sich weiß, muss niemand noch einmal tippen. */
	function suggest(): CheckConfig {
		const url = Object.values(entry.fields).find((v) => /^https?:\/\//.test(v));
		const ip = entry.interfaces.flatMap((n) => n.addresses)[0];
		return { kind: url ? 'http' : 'ping', target: url ?? ip ?? '', interval: 300, insecure: false, enabled: true };
	}
	const hints = { http: m.check_hint_http(), tcp: m.check_hint_tcp(), ping: m.check_hint_ping() };

	async function attempt() {
		trying = true;
		tried = blocked = '';
		problems = {};
		try {
			const r = await api.tryCheck($state.snapshot(form));
			tried = r.error ? m.check_try_failed({ reason: checkError(r.error) }) : m.check_try_ok({ ms: r.latencyMs });
			if (r.error === 'blocked') blocked = form.target;
		} catch (e) {
			problems = fieldErrors(e);
			tried = errorText(e);
		} finally {
			trying = false;
		}
	}
	async function submit() {
		await api.saveCheck(entry.id, $state.snapshot(form));
		await workspace.refreshChecks();
	}
	async function remove() {
		try {
			await api.removeCheck(entry.id);
			await workspace.refreshChecks();
			onclose();
		} catch (e) {
			tried = errorText(e);
		}
	}
</script>

<Dialog title={m.check_title({ title: entry.title })} submit={m.save()} onsubmit={submit} {onclose}>
	{#snippet children(errors)}
		<div class="two">
			<div><label for="{uid}-kind">{m.check_kind()}</label>
				<select id="{uid}-kind" bind:value={form.kind}><option value="http">HTTP</option><option value="tcp">TCP</option><option value="ping">Ping</option></select></div>
			<div><label for="{uid}-every">{m.check_interval()}</label>
				<select id="{uid}-every" bind:value={form.interval}>
					{#each [...new Set([60, 300, 900, 3600, form.interval])].sort((a, b) => a - b) as s (s)}<option value={s}>{s % 60 ? m.check_seconds({ count: s }) : m.check_minutes({ count: s / 60 })}</option>{/each}
				</select></div>
		</div>
		<TextField label={m.check_target()} class="mono" bind:value={form.target} placeholder={hints[form.kind]} error={errors.target ?? problems.target} maxlength={2000} autocomplete="off" />
		{#if form.kind === 'http'}<label class="check"><input type="checkbox" bind:checked={form.insecure} />{m.check_insecure()}</label>{/if}
		<label class="check"><input type="checkbox" bind:checked={form.enabled} />{m.check_enabled()}</label>
		<div class="actions">
			<button type="button" onclick={attempt} disabled={trying || !form.target}>{m.check_try()}</button>
			{#if existing}<button type="button" class="danger" onclick={remove}>{m.check_remove()}</button>{/if}
		</div>
		{#if existing}<p class="muted">{m.check_forgets()}</p>{/if}
		{#if tried}<p role="status">{tried}</p>{/if}
		{#if blocked}<AllowHint addresses={[blocked]} />{/if}
	{/snippet}
</Dialog>

<style>
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
	.check { display: flex; align-items: center; gap: 8px; margin: 0; color: var(--text); font-size: 14px; }
</style>
