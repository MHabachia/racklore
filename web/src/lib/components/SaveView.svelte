<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import type { ViewConfig } from '#lib/api/client.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { savedViews, viewHref } from '#lib/views.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';

	/** id: die gerade geöffnete gespeicherte Ansicht oder ''. */
	let { config, id }: { config: ViewConfig; id: string } = $props();
	const uid = $props.id();
	const current = $derived(savedViews.byId.get(id));
	const changed = $derived(!!current && viewHref(current.config) !== viewHref(config));
	const pinned = $derived(savedViews.pinned.includes(id));
	let dialog = $state<'' | 'save' | 'delete'>('');
	let name = $state('');
	let shared = $state(false);

	async function attempt(action: () => Promise<unknown>, done = '') {
		try {
			await action();
			if (done) workspace.notice = done;
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	onMount(() => void attempt(() => savedViews.load()));

	function open() {
		name = '';
		shared = false;
		dialog = 'save';
	}
	async function create() {
		const v = await savedViews.save('', { name, shared, config });
		workspace.notice = m.saved();
		await goto(viewHref(v.config, v.id), { replace: true, reset: false });
	}
	async function remove() {
		await savedViews.remove(id);
		workspace.notice = m.deleted();
		await goto(viewHref(config), { replace: true, reset: false });
	}
</script>

<div class="actions">
	{#if savedViews.list.length}
		<select aria-label={m.view_choose()} value={current ? id : ''} onchange={(e) => { const v = savedViews.byId.get(e.currentTarget.value); if (v) void goto(viewHref(v.config, v.id)); }}>
			<option value="" disabled>{m.view_saved()}</option>
			{#each savedViews.list as v (v.id)}<option value={v.id}>{v.name}</option>{/each}
		</select>
	{/if}
	{#if current}
		<button aria-pressed={pinned} onclick={() => attempt(() => savedViews.togglePin(id), pinned ? '' : m.view_pinned())}>{pinned ? m.view_unpin() : m.view_pin()}</button>
		{#if current.mine && changed}<button onclick={() => attempt(() => savedViews.save(id, { name: current.name, shared: current.shared, config }), m.saved())}>{m.view_save_changes()}</button>{/if}
		{#if current.mine}<button class="danger" onclick={() => (dialog = 'delete')}>{m.delete()}</button>{/if}
	{/if}
	<button onclick={open}>{m.view_save()}</button>
</div>

{#if dialog === 'save'}
	<Dialog title={m.view_save()} submit={m.save()} onsubmit={create} onclose={() => (dialog = '')}>
		{#snippet children(errors)}
			<div>
				<label for="{uid}-name">{m.view_name()}</label>
				<input id="{uid}-name" bind:value={name} maxlength="100" aria-invalid={!!errors.name} />
				{#if errors.name}<p class="problem">{errors.name}</p>{/if}
			</div>
			{#if savedViews.canShare}
				<div>
					<label class="check"><input type="checkbox" bind:checked={shared} />{m.view_shared()}</label>
					<p class="muted">{m.view_shared_hint()}</p>
				</div>
			{/if}
		{/snippet}
	</Dialog>
{:else if dialog === 'delete' && current}
	<Dialog title={m.view_delete_title({ name: current.name })} submit={m.delete()} danger onsubmit={remove} onclose={() => (dialog = '')}>
		{#snippet children()}<p>{m.view_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	select { width: auto; max-width: 240px; }
	.check { display: flex; align-items: center; gap: 8px; color: var(--text); font-size: 14px; }
</style>
