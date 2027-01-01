<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, type Entry, type EntryType } from '#lib/api/client.ts';
	import Properties from '#lib/components/Properties.svelte';
	import Prose from '#lib/components/Prose.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { errorText, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { theme } from '#lib/theme.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	let entry = $state.raw<Entry | null>(null);
	let type = $state.raw<EntryType | undefined>();
	let error = $state('');

	onMount(() => {
		// Auf Papier immer hell. Die gespeicherte Einstellung bleibt unberührt.
		const before = theme.light;
		theme.show(true);
		void load();
		return () => theme.show(before);
	});
	async function load() {
		try {
			await workspace.load(); // Verweise in den Eigenschaften brauchen Baum und Typen
			entry = await api.entry(page.params.id ?? '');
			type = workspace.typeById.get(entry.typeId);
		} catch (e) {
			if (e instanceof ApiError && e.status === 401) await goto(`/login?next=${encodeURIComponent(page.url.pathname)}`);
			else error = errorText(e);
		}
	}
</script>

<svelte:head><title>{entry?.title ?? m.print_view()}</title></svelte:head>

<main>
	{#if error}<p class="alert" role="alert">{error}</p>
	{:else if entry && type}
		<p class="tools"><button class="primary" onclick={() => print()}>{m.print()}</button> <span class="muted">{m.print_hint()}</span></p>
		<h1>{entry.title}</h1>
		<p class="muted">{typeName(type)}{#if entry.status}, {statusLabel(entry.status)}{/if}, {m.updated({ when: formatRelative(entry.updatedAt, getLocale()) })}</p>
		<Properties {entry} {type} />
		<Prose html={entry.html} />
	{:else}<p class="muted" role="status">{m.loading()} …</p>{/if}
</main>

<style>
	main { max-width: 800px; margin: 0 auto; padding: 24px; }
	h1 { margin-bottom: 4px; font-size: 24px; }
	.tools { margin-bottom: 20px; }
	main > :global(.prose) { margin-top: 20px; max-width: none; }
	@media print {
		.tools, main :global(.copy) { display: none; }
		main { max-width: none; padding: 0; }
		main :global(.prose pre) { white-space: pre-wrap; }
		main :global(:is(pre, img, tr, .callout)) { break-inside: avoid; }
	}
</style>
