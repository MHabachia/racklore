<script lang="ts">
	import type { Role } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	let { roles, value = $bindable(), error }: { roles: Role[]; value: string[]; error?: string } = $props();
</script>

<fieldset>
	<legend class="label">{m.roles()}</legend>
	{#each roles as r (r.id)}
		<label><input type="checkbox" value={r.id} bind:group={value} />{r.name}</label>
	{/each}
	{#if error}<p class="problem">{error}</p>{/if}
</fieldset>

<style>
	fieldset { margin: 0; padding: 0; border: 0; }
	label { display: flex; align-items: center; gap: 8px; min-height: 26px; margin: 0; color: var(--text); font-size: 14px; }
</style>
