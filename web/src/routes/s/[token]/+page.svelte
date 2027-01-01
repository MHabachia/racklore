<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, type SharedPage } from '#lib/api/client.ts';
	import Prose from '#lib/components/Prose.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let shared = $state.raw<SharedPage | null>(null);
	let error = $state('');
	onMount(async () => {
		try {
			shared = await api.sharedPage(page.params.token ?? '');
		} catch (e) {
			error = e instanceof ApiError && e.status === 404 ? m.share_gone() : errorText(e);
		}
	});
</script>

<svelte:head><title>{shared?.title ?? 'Racklore'}</title><meta name="robots" content="noindex" /></svelte:head>

<main>
	{#if shared}
		<h1>{shared.title}</h1>
		<p class="muted">{m.updated({ when: formatRelative(shared.updatedAt, getLocale()) })}</p>
		<Prose html={shared.html} />
	{:else if error}<p class="alert" role="alert">{error}</p>
	{:else}<p class="muted" role="status">{m.loading()} …</p>{/if}
</main>

<style>
	main { max-width: 820px; margin: 0 auto; padding: 32px 20px 60px; }
	h1 { margin-bottom: 4px; font-size: 24px; overflow-wrap: anywhere; }
	main > :global(.prose) { margin-top: 22px; }
</style>
