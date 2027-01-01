<script lang="ts">
	// Was über ein Kabel bekannt ist, als eine Zeile Text.
	import type { Cable } from '#lib/api/client.ts';
	import { formatSpeed, formatVlans } from '#lib/cable.ts';
	import { mediumLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	let { cable }: { cable: Cable } = $props();
	const vlan = $derived([
		...(cable.untagged ? [m.cable_vlan_untagged({ id: cable.untagged })] : []),
		...(cable.tagged.length ? [m.cable_vlan_tagged({ ids: formatVlans(cable.tagged) })] : [])
	].join(', '));
	const rest = $derived([cable.medium && mediumLabel(cable.medium), cable.speed && formatSpeed(cable.speed, getLocale()), cable.label].filter(Boolean).join(', '));
</script>

<span class="facts"><span>{vlan || m.cable_vlan_none()}</span>{#if rest}<span>{rest}</span>{/if}{#if cable.note}<span>{cable.note}</span>{/if}</span>

<style>
	.facts { display: flex; flex-wrap: wrap; gap: 0 12px; color: var(--muted); font-size: 12.5px; }
</style>
