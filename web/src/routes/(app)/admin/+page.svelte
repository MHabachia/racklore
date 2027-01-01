<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Account, type Role } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import RoleChecks from '#lib/components/RoleChecks.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	type Open = { kind: 'new' } | { kind: 'edit' | 'password' | 'delete' | 'mfa'; user: Account };
	let users = $state.raw<Account[]>([]);
	let roles = $state.raw<Role[]>([]);
	let error = $state('');
	let open = $state.raw<Open | null>(null);
	let form = $state({ username: '', displayName: '', password: '', roles: [] as string[], disabled: false });
	const roleName = $derived(new Map(roles.map((r) => [r.id, r.name])));

	async function load() {
		error = '';
		try {
			[users, roles] = await Promise.all([api.users(), api.roles()]);
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	function show(next: Open) {
		const u = 'user' in next ? next.user : null;
		form = { username: u?.username ?? '', displayName: u?.displayName ?? '', password: '', roles: u ? [...u.roles] : ['viewer'], disabled: u?.disabled ?? false };
		open = next;
	}
	const run = (action: () => Promise<unknown>) => async () => {
		await action();
		workspace.notice = m.saved();
		await load();
	};
</script>

<div class="head">
	<p class="muted">{m.users_intro()}</p>
	<button class="primary" onclick={() => show({ kind: 'new' })}>{m.user_new()}</button>
</div>
{#if error}<p class="alert" role="alert">{error}</p>{/if}
<ul>
	{#each users as u (u.id)}
		<li class={{ off: u.disabled }}>
			<div><strong>{u.displayName}</strong> <span class="muted">{u.username}</span></div>
			<div class="muted">
				{[...u.roles.map((r) => roleName.get(r) ?? r), ...(u.mfa ? [m.mfa_short()] : []), ...u.providers.map((p) => p.toUpperCase()), ...(u.disabled ? [m.user_disabled()] : [])].join(', ')}
			</div>
			<div class="actions">
				<button onclick={() => show({ kind: 'edit', user: u })}>{m.edit()}</button>
				<button onclick={() => show({ kind: 'password', user: u })}>{m.password()}</button>
				{#if u.mfa}<button onclick={() => show({ kind: 'mfa', user: u })}>{m.mfa_reset()}</button>{/if}
				{#if u.id !== workspace.user?.id}<button class="danger" onclick={() => show({ kind: 'delete', user: u })}>{m.delete()}</button>{/if}
			</div>
		</li>
	{/each}
</ul>

{#if open}
	{const current = $derived(open)}
	{const close = () => (open = null)}
	{#if current.kind === 'new'}
		<Dialog title={m.user_new()} submit={m.setup_submit()} onclose={close} onsubmit={run(() => api.createUser(form))}>
			{#snippet children(errors)}
				<TextField label={m.username()} bind:value={form.username} autocomplete="off" autocapitalize="none" error={errors.username} />
				<TextField label={m.display_name()} bind:value={form.displayName} autocomplete="off" error={errors.displayName} />
				<TextField label={m.password()} type="password" bind:value={form.password} autocomplete="new-password" hint={m.password_hint()} error={errors.password} />
				<RoleChecks {roles} bind:value={form.roles} error={errors.roles} />
			{/snippet}
		</Dialog>
	{:else if current.kind === 'edit'}
		<Dialog title={current.user.username} submit={m.save()} onclose={close} onsubmit={run(() => api.updateUser(current.user.id, { displayName: form.displayName, disabled: form.disabled, roles: form.roles }))}>
			{#snippet children(errors)}
				<TextField label={m.display_name()} bind:value={form.displayName} autocomplete="off" error={errors.displayName} />
				<RoleChecks {roles} bind:value={form.roles} error={errors.roles} />
				<label class="check"><input type="checkbox" bind:checked={form.disabled} />{m.user_disable()}</label>
			{/snippet}
		</Dialog>
	{:else if current.kind === 'password'}
		<Dialog title={m.user_password_title({ name: current.user.username })} submit={m.save()} onclose={close} onsubmit={run(() => api.resetPassword(current.user.id, form.password))}>
			{#snippet children(errors)}
				<p>{m.user_password_text()}</p>
				<TextField label={m.password_new()} type="password" bind:value={form.password} autocomplete="new-password" hint={m.password_hint()} error={errors.password} />
			{/snippet}
		</Dialog>
	{:else if current.kind === 'mfa'}
		<Dialog title={m.mfa_reset()} submit={m.mfa_reset()} danger onclose={close} onsubmit={run(() => api.resetMFA(current.user.id))}>
			{#snippet children()}<p>{m.user_mfa_text({ name: current.user.username })}</p>{/snippet}
		</Dialog>
	{:else}
		<Dialog title={m.delete_title({ title: current.user.username })} submit={m.delete()} danger onclose={close} onsubmit={run(() => api.removeUser(current.user.id))}>
			{#snippet children()}<p>{m.user_delete_text()}</p>{/snippet}
		</Dialog>
	{/if}
{/if}

<style>
	.head { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 12px; }
	ul { border-top: 1px solid var(--line); }
	li { display: grid; grid-template-columns: 220px minmax(0, 1fr) auto; align-items: center; gap: 6px 14px; padding: 7px 4px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	.off strong { text-decoration: line-through; }
	.check { display: flex; align-items: center; gap: 8px; color: var(--text); font-size: 14px; }
	@container main (width < 760px) { li { grid-template-columns: minmax(0, 1fr); } }
</style>
