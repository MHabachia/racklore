<script lang="ts">
	import BootOrder from '#lib/components/BootOrder.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<svelte:head><title>{m.boot()} – Racklore</title></svelte:head>

<div class="page">
	<div class="head"><h1>{m.boot()}</h1><a class="button" href="/print/boot-order" target="_blank">{m.print_view()}</a></div>
	<p class="muted">{m.boot_text()}</p>
	<BootOrder />
</div>

<style>
	.page { max-width: 1320px; margin-inline: auto; padding: 24px 32px 48px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
	h1 { margin-right: auto; }
	.page > p { max-width: 70ch; margin: 6px 0 24px; }
	@media (width < 720px) { .page { padding: 16px 16px 40px; } }
</style>
