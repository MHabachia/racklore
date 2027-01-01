<script lang="ts">
	// Gemessene Erreichbarkeit. Der Status daneben ist das, was jemand eingetragen hat.
	import type { Check } from '#lib/api/client.ts';
	import { formatRelative } from '#lib/format.ts';
	import { checkError } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Icon from './Icon.svelte';
	let { check, short = false }: { check: Check; short?: boolean } = $props();

	const text = $derived(
		!check.enabled ? m.check_paused()
		: check.state === 'up' ? m.check_up({ ms: check.latencyMs })
		: check.state === 'down' ? m.check_down({ when: formatRelative(check.since, getLocale()) })
		: check.error ? m.check_retry() : m.check_unknown()
	);
</script>

{#if !short}
	<span class="reach {check.enabled ? check.state : ''}"><Icon name="pulse" size={14} />{text}{#if check.error && check.enabled}<span class="muted">({checkError(check.error)})</span>{/if}</span>
{:else if check.enabled && check.state === 'down'}
	<span class="reach down" title={text}><Icon name="pulse" size={14} /><span class="visually-hidden">{text}</span></span>
{/if}

<style>
	.reach { display: inline-flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 0 6px; }
	.reach > :global(svg) { color: var(--off); }
	.up > :global(svg) { color: var(--ok); }
	.down > :global(svg) { color: var(--bad); }
</style>
