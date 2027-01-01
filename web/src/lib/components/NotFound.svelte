<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
</script>

<div class="stack">
	<h1>{m.not_found_title()}</h1>
	<p>{m.not_found_text()}</p>
	<p><a class="button" href="/">{m.overview()}</a></p>
</div>

<style>
	div { padding: 20px 24px; }
	h1 { font-size: 20px; }
</style>
