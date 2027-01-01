<script lang="ts">
	// Jeder Status hat eine eigene Form, damit er ohne Farbsehen erkennbar ist.
	import { statusLabel } from '#lib/messages.ts';
	// notable schreibt nur Abweichungen aus: „Aktiv“ in jeder Zeile lenkt von dem ab, was Aufmerksamkeit braucht.
	// svg: ohne HTML-Hülle, für den Einsatz innerhalb eines anderen SVG.
	let { status, label = false, svg = false }: { status: string; label?: boolean | 'notable'; svg?: boolean } = $props();
</script>

{#snippet shape()}
	{#if status === 'active'}<circle cx="6" cy="6" r="4.5" />
	{:else if status === 'planned'}<circle cx="6" cy="6" r="3.8" class="ring" />
	{:else if status === 'maintenance'}<path d="M6 1 11.2 10.6H.8z" />
	{:else if status === 'offline'}<path d="m2.5 2.5 7 7m0-7-7 7" class="cross" />
	{:else}<rect x="1.5" y="4.5" width="9" height="3" />{/if}
{/snippet}

{#if status && svg}<g class="shape {status}">{@render shape()}</g>
{:else if status}
	<span class="led {status}" title={statusLabel(status)}>
		<svg viewBox="0 0 12 12" width="11" height="11" aria-hidden="true">{@render shape()}</svg>
		<span class={{ 'visually-hidden': !label || (label === 'notable' && status === 'active') }}>{statusLabel(status)}</span>
	</span>
{/if}

<style>
	.led { display: inline-flex; flex: none; align-items: center; gap: 6px; position: relative; color: var(--off); }
	.led span { color: var(--text); }
	.shape { color: var(--off); }
	.active { color: var(--ok); }
	.planned { color: var(--info); }
	.maintenance { color: var(--warn); }
	.offline { color: var(--bad); }
	svg, .shape { fill: currentColor; }
	.ring, .cross { fill: none; stroke: currentColor; stroke-width: 1.8; }
	.cross { stroke-width: 2.4; }
</style>
