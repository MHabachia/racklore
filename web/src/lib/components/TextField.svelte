<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	interface Props extends HTMLInputAttributes {
		label: string;
		value: string;
		hint?: string;
		error?: string;
	}
	let { label, value = $bindable(), hint, error, ...rest }: Props = $props();
	const uid = $props.id();
</script>

<div>
	<label for={uid}>{label}</label>
	<input id={uid} bind:value {...rest} aria-invalid={!!error} aria-describedby={error || hint ? `${uid}-note` : undefined} />
	{#if error}<p class="problem" id="{uid}-note">{error}</p>
	{:else if hint}<p class="hint muted" id="{uid}-note">{hint}</p>{/if}
</div>

<style>
	.hint { margin-top: 3px; font-size: 12.5px; }
</style>
