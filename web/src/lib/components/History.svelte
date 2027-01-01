<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Entry, type EntryInput, type EntryType, type Revision } from '#lib/api/client.ts';
	import { describe } from '#lib/describe.ts';
	import { formatRelative } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Diff from './Diff.svelte';

	let { entry, type, onrestore }: { entry: Entry; type: EntryType; onrestore: (e: Entry) => void } = $props();

	let revisions = $state.raw<Revision[]>([]);
	let selected = $state(0);
	let against = $state<'previous' | 'current'>('previous');
	let pair = $state.raw<{ before: EntryInput; after: EntryInput } | null>(null);
	let error = $state('');
	let busy = $state(false);
	const loaded = new Map<number, EntryInput>();
	const empty: EntryInput = { title: '', status: '', body: '', fields: {}, interfaces: [], ports: [], tags: [] };
	const index = $derived(revisions.findIndex((r) => r.number === selected));

	async function content(n: number | undefined): Promise<EntryInput> {
		if (n === undefined) return empty;
		const known = loaded.get(n);
		if (known) return known;
		const c = await api.revision(entry.id, n);
		loaded.set(n, c);
		return c;
	}

	let request = 0;
	async function show(n: number, mode = against) {
		selected = n;
		against = mode;
		const mine = ++request;
		try {
			const i = revisions.findIndex((r) => r.number === n);
			const next = mode === 'previous'
				? { before: await content(revisions[i + 1]?.number), after: await content(n) }
				: { before: await content(n), after: await content(revisions[0]?.number) };
			if (mine !== request) return; // inzwischen wurde etwas anderes gewählt
			pair = next;
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}

	async function restore() {
		busy = true;
		try {
			onrestore(await api.restore(entry.id, selected, entry.revision));
		} catch (e) {
			error = errorText(e);
		} finally {
			busy = false;
		}
	}

	onMount(async () => {
		try {
			revisions = await api.revisions(entry.id);
			if (revisions[0]) await show(revisions[0].number);
		} catch (e) {
			error = errorText(e);
		}
	});
</script>

{#if error}<p class="alert" role="alert">{error}</p>{/if}
<div class="history">
	<ol>
		{#each revisions as r, i (r.number)}
			<li>
				<button class="quiet" aria-current={r.number === selected ? 'true' : undefined} onclick={() => show(r.number)}>
					<strong>{m.version({ n: r.number })}{i === 0 ? ` (${m.version_current()})` : ''}</strong>
					<span class="muted">{formatRelative(r.createdAt, getLocale())}{r.userName ? `, ${r.userName}` : ''}</span>
				</button>
			</li>
		{/each}
	</ol>
	{#if pair}
		<div class="stack">
			<div class="actions">
				<select aria-label={m.compare()} value={against} onchange={(e) => show(selected, e.currentTarget.value as typeof against)}>
					<option value="previous">{m.compare_previous()}</option>
					<option value="current">{m.compare_current()}</option>
				</select>
				{#if entry.canEdit && index > 0}<button onclick={restore} disabled={busy}>{m.restore_version({ n: selected })}</button>{/if}
			</div>
			<Diff label={m.properties()} before={describe(pair.before, type)} after={describe(pair.after, type)} />
			<Diff label={m.page()} before={pair.before.body} after={pair.after.body} />
		</div>
	{/if}
</div>

<style>
	.history { display: grid; grid-template-columns: 210px minmax(0, 1fr); gap: 20px; align-items: start; }
	ol { margin: 0; padding: 0; list-style: none; max-height: 70vh; overflow-y: auto; }
	li button { display: grid; justify-content: stretch; gap: 0; width: 100%; padding: 6px 10px; text-align: left; white-space: normal; }
	li strong { font-weight: 500; }
	li button[aria-current] { background: var(--raised);  }
	.actions select { width: auto; }
	@container main (width < 760px) { .history { grid-template-columns: minmax(0, 1fr); } ol { max-height: 200px; } }
</style>
