<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Source } from '#lib/api/client.ts';
	import AllowHint from '#lib/components/AllowHint.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import SourceDialog from '#lib/components/SourceDialog.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { errorText, sourceError, sourceHint, sourceKinds } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	let sources = $state.raw<Source[] | null>(null);
	let error = $state('');
	let editing = $state.raw<Source | 'new' | null>(null);
	let deleting = $state.raw<Source | null>(null);
	const busy = $derived(sources?.some((s) => s.running) ?? false);

	async function load() {
		try {
			sources = await api.sources();
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	// Solange gelesen wird, soll das Ergebnis ohne Neuladen erscheinen.
	$effect(() => {
		if (!busy) return;
		const timer = setInterval(load, 1500);
		return () => {
			clearInterval(timer);
			workspace.refreshFinds().catch(console.error); // die nächste Abfrage versucht es wieder
		};
	});

	async function scan(id: string) {
		try {
			await api.scanSource(id);
			await load();
			await workspace.refreshFinds(); // ein kurzer Scan ist womöglich schon fertig
		} catch (e) {
			error = errorText(e);
		}
	}
</script>

<div class="head">
	<p class="muted">{m.sources_intro()}</p>
	<button class="primary" onclick={() => (editing = 'new')}>{m.sources_setup()}</button>
</div>
{#if error}<p class="alert" role="alert">{error}</p>{/if}
{#if sources?.length}
	<ul>
		{#each sources as s (s.id)}
			<li>
				<div class="row">
					<div>
						<strong>{s.name}</strong> <span class="tag">{sourceKinds[s.kind]}</span><br />
						<span class="mono muted">{s.urls.join(', ')}</span>
					</div>
					<div class="actions">
						<button onclick={() => scan(s.id)} disabled={s.running}>{s.running ? `${m.source_scanning()} …` : m.source_scan()}</button>
						<button onclick={() => (editing = s)}>{m.edit()}</button>
						<button class="danger" onclick={() => (deleting = s)}>{m.delete()}</button>
					</div>
				</div>
				{#if s.error}
					<p class="alert">{m.source_state_failed({ reason: sourceError(s.error) })}{#if s.succeededAt}<br /><span class="muted">{m.source_last_ok({ when: formatRelative(s.succeededAt, getLocale()) })}</span>{/if}</p>
					{#if s.error === 'blocked'}<AllowHint addresses={s.urls} />{/if}
				{:else}
					<p class="muted">{s.succeededAt ? m.source_state_ok({ count: s.count, when: formatRelative(s.succeededAt, getLocale()) }) : m.source_state_never()}</p>
					{#each s.hints as h (h.code)}<p class="hint">{sourceHint(h.code, h.count)}</p>{/each}
				{/if}
			</li>
		{/each}
	</ul>
{:else if sources}<p class="muted">{m.sources_none()}</p>{/if}

{#if editing}
	{const current = $derived(editing)}
	<SourceDialog source={current === 'new' ? undefined : current} onclose={() => (editing = null)} onsaved={(s) => scan(s.id)} />
{/if}
{#if deleting}
	{const current = $derived(deleting)}
	<Dialog title={m.delete_title({ title: current.name })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeSource(current.id); await load(); await workspace.refreshFinds(); }}>
		{#snippet children()}<p>{m.source_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.head { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 12px; }
	.head button { flex: none; }
	ul { margin-bottom: 14px; border-top: 1px solid var(--line); }
	li { display: grid; gap: 6px; padding: 12px 4px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	.row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 14px; }
	.hint { padding-left: 10px; box-shadow: inset 3px 0 var(--warn); font-size: 13.5px; }
</style>
