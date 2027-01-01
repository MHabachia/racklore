<script lang="ts">
	import { page } from '$app/state';
	import FileView from '#lib/components/FileView.svelte';
	const id = $derived(page.params.id ?? '');
</script>

{#key id}<FileView {id} />{/key}
