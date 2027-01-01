<script lang="ts">
	import type { Check } from '#lib/api/client.ts';
	import { formatMoment } from '#lib/format.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Icon from './Icon.svelte';
	let { check }: { check: Check } = $props();
	const over = $derived(!!check.certExpires && Date.parse(check.certExpires) <= Date.now());
</script>

{#if check.certExpires}
	{const when = $derived(formatMoment(check.certExpires, getLocale()))}
	<span class={{ warn: check.certWarning, over, muted: !check.certWarning }}>{#if check.certWarning}<Icon name="incident" size={14} />{/if}{over ? m.cert_over({ when }) : check.certWarning ? m.cert_soon({ when }) : m.cert_until({ when })}</span>
{/if}

<style>
	span { display: inline-flex; align-items: center; gap: 6px; font-size: 13px; }
	.warn > :global(svg) { color: var(--warn); }
	.over > :global(svg) { color: var(--bad); }
</style>
