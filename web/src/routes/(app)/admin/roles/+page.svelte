<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Role } from '#lib/api/client.ts';
	import AclDialog from '#lib/components/AclDialog.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';

	let roles = $state.raw<Role[]>([]);
	let error = $state('');
	let editing = $state.raw<Role | 'new' | null>(null);
	let deleting = $state.raw<Role | null>(null);
	let rights = $state(false);
	let name = $state('');

	async function load() {
		error = '';
		try {
			roles = await api.roles();
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);
</script>

<div class="head">
	<p class="muted">{m.roles_intro()}</p>
	<div class="actions">
		<button onclick={() => (rights = true)}>{m.rights_root()}</button>
		<button class="primary" onclick={() => { name = ''; editing = 'new'; }}>{m.role_new()}</button>
	</div>
</div>
{#if error}<p class="alert" role="alert">{error}</p>{/if}
<ul>
	{#each roles as r (r.id)}
		<li>
			<strong>{r.name}</strong>
			<span class="muted">{m.role_users({ count: r.users })}{#if r.admin}, {m.role_admin()}{/if}</span>
			{#if !r.builtin}
				<span class="actions">
					<button onclick={() => { name = r.name; editing = r; }}>{m.rename()}</button>
					<button class="danger" onclick={() => (deleting = r)}>{m.delete()}</button>
				</span>
			{/if}
		</li>
	{/each}
</ul>

{#if rights}<AclDialog title={m.top_level()} onclose={() => (rights = false)} />{/if}
{#if editing}
	{const current = $derived(editing)}
	<Dialog title={current === 'new' ? m.role_new() : current.name} submit={m.save()} onclose={() => (editing = null)}
		onsubmit={async () => { await api.saveRole(current === 'new' ? '' : current.id, name); await load(); }}>
		{#snippet children(errors)}<TextField label={m.name()} bind:value={name} maxlength={50} error={errors.name} />{/snippet}
	</Dialog>
{/if}
{#if deleting}
	{const current = $derived(deleting)}
	<Dialog title={m.delete_title({ title: current.name })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeRole(current.id); await load(); }}>
		{#snippet children()}<p>{m.role_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; margin-bottom: 12px; }
	.head p { flex: 1 1 320px; }
	ul { border-top: 1px solid var(--line); }
	li { display: grid; grid-template-columns: 220px minmax(0, 1fr) auto; align-items: center; gap: 12px; min-height: 44px; padding: 6px 4px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	@container main (width < 640px) { li { grid-template-columns: minmax(0, 1fr); } }
</style>
