<script lang="ts">
	import { page } from '$app/state';
	import EntryView from '#lib/components/EntryView.svelte';
	const id = $derived(page.params.id ?? '');
</script>

<!-- Neuer Eintrag, neue Ansicht: So bleibt kein Bearbeitungsstand des vorherigen übrig. -->
{#key id}<EntryView {id} />{/key}
