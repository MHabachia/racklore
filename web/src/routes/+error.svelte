<script lang="ts">
	import { page } from '$app/state';
	import AuthCard from '#lib/components/AuthCard.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<AuthCard title={page.status === 404 ? m.not_found_title() : m.error_internal()}>
	<a class="button" href="/">{m.overview()}</a>
</AuthCard>
