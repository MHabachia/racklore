<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { ApiError } from '#lib/api/client.ts';
	import BootOrder from '#lib/components/BootOrder.svelte';
	import { formatMoment } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { theme } from '#lib/theme.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	let ready = $state(false);
	let error = $state('');
	onMount(() => {
		// Auf Papier immer hell. Die gespeicherte Einstellung bleibt unberührt.
		const before = theme.light;
		theme.show(true);
		workspace.load().then(
			() => (ready = true), // die Symbole brauchen die Typen
			(e) => {
				if (e instanceof ApiError && e.status === 401) void goto('/login?next=%2Fprint%2Fboot-order');
				else error = errorText(e);
			}
		);
		return () => theme.show(before);
	});
</script>

<svelte:head><title>{m.boot()}</title></svelte:head>

<main>
	{#if error}<p class="alert" role="alert">{error}</p>
	{:else if ready}
		<p class="tools"><button class="primary" onclick={() => print()}>{m.print()}</button> <span class="muted">{m.print_hint()}</span></p>
		<h1>{m.boot()}</h1>
		<p class="muted when">{m.boot_as_of({ when: formatMoment(new Date().toISOString(), getLocale()) })}</p>
		<p class="when">{m.boot_text()}</p>
		<BootOrder />
	{:else}<p class="muted" role="status">{m.loading()} …</p>{/if}
</main>

<style>
	main { max-width: 800px; margin: 0 auto; padding: 24px; }
	h1 { margin-bottom: 4px; }
	.tools, .when { margin-bottom: 14px; }
	@media print {
		.tools { display: none; }
		main { max-width: none; padding: 0; }
	}
</style>
