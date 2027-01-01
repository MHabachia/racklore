<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Account, type AuditEntry } from '#lib/api/client.ts';
	import { formatMoment } from '#lib/format.ts';
	import { areaLabel, errorText, eventLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	const groups = ['entry', 'folder', 'comment', 'relation', 'rack', 'file', 'file_folder', 'share', 'acl', 'login', 'user', 'role', 'token', 'mfa', 'identity', 'webhook', 'type', 'library', 'view', 'check'];
	let entries = $state.raw<AuditEntry[]>([]);
	let users = $state.raw<Account[]>([]);
	let more = $state(false);
	let error = $state('');
	let group = $state('');
	let user = $state('');

	async function load(before = '') {
		error = '';
		try {
			const r = await api.audit({ group, user, before });
			entries = before ? [...entries, ...r.entries] : r.entries;
			more = r.more;
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(async () => {
		void load();
		try {
			users = await api.users();
		} catch (e) {
			error = errorText(e);
		}
	});
	const detail = (e: AuditEntry) =>
		Object.entries((e.detail ?? {}) as Record<string, unknown>).map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : v}`).join(', ');
</script>

<form>
	<select bind:value={group} onchange={() => load()} aria-label={m.audit_group()}>
		<option value="">{m.audit_all()}</option>
		{#each groups as g (g)}<option value={g}>{areaLabel(g)}</option>{/each}
	</select>
	<select bind:value={user} onchange={() => load()} aria-label={m.username()}>
		<option value="">{m.audit_everyone()}</option>
		{#each users as u (u.id)}<option value={u.id}>{u.username}</option>{/each}
	</select>
</form>
{#if error}<p class="alert" role="alert">{error}</p>{/if}
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="scroll" tabindex="0" role="region" aria-label={m.audit()}>
	<table>
		<thead><tr><th>{m.when()}</th><th>{m.username()}</th><th>{m.event()}</th><th>{m.audit_subject()}</th><th>{m.audit_detail()}</th></tr></thead>
		<tbody>
			{#each entries as e (e.id)}
				<tr><td class="time">{formatMoment(e.at, getLocale())}</td><td>{e.user || '–'}</td><td>{eventLabel(e.action)}</td><td>{e.title || '–'}</td><td class="muted">{detail(e)}</td></tr>
			{/each}
		</tbody>
	</table>
</div>
{#if !entries.length && !error}<p class="muted">{m.audit_none()}</p>{/if}
{#if more}<p class="more"><button onclick={() => load(entries.at(-1)?.id)}>{m.search_more()}</button></p>{/if}

<style>
	form { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
	select { width: auto; }
	.scroll { overflow-x: auto; }
	table { width: 100%; min-width: 720px; border-collapse: collapse; font-size: 13px; }
	th, td { padding: 6px 12px 6px 0; border-bottom: 1px solid var(--line); text-align: left; vertical-align: top; overflow-wrap: anywhere; }
	th { white-space: nowrap; color: var(--muted); font-weight: 400; }
	.time { white-space: nowrap; font-variant-numeric: tabular-nums; }
	.more { margin-top: 12px; }
</style>
