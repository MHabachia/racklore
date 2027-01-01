<script lang="ts">
	// Linienprobe für die Legende des Netzplans.
	import type { Way } from '#lib/graph/facts.ts';
	let { way = 'lan', color = 'var(--text)' }: { way?: Way; color?: string } = $props();
</script>

<svg viewBox="0 0 34 10" width="34" height="10" class={way} aria-hidden="true"><path d="M3 5h28" style:stroke={color} /></svg>

<style>
	svg { flex: none; fill: none; stroke-width: 3.5; }
	.wifi { stroke-width: 4.5; stroke-dasharray: 0.1 7; stroke-linecap: round; }
	.unknown { stroke-width: 2.5; stroke-dasharray: 8 5; }
</style>
