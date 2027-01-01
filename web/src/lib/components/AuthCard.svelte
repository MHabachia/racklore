<script lang="ts">
	import type { Snippet } from 'svelte';
	import Brand from './Brand.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale, locales, setLocale } from '#lib/paraglide/runtime.js';
	let { title, children }: { title: string; children: Snippet } = $props();
</script>

<svelte:head><title>{title} – Racklore</title></svelte:head>

<main>
	<section>
		<p><Brand size={30} /></p>
		<h1>{title}</h1>
		{@render children()}
	</section>
	<nav aria-label={m.language()}>
		{#each locales as l (l)}
			<button class="quiet" aria-pressed={l === getLocale()} onclick={() => setLocale(l)}>{l === 'de' ? 'Deutsch' : 'English'}</button>
		{/each}
	</nav>
</main>

<style>
	main { display: grid; align-content: center; justify-items: center; gap: 12px; min-height: 100%; padding: 24px 12px; }
	section { width: min(400px, 100%); padding: 28px; border-radius: 16px; background: var(--panel); }
	p { margin-bottom: 24px; }
	h1 { margin-bottom: 14px; font-size: 20px; }
	button[aria-pressed='true'] { text-decoration: underline; text-underline-offset: 4px; }
</style>
