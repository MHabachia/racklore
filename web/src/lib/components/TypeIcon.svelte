<script lang="ts">
	// Symbol eines Eintragstyps in der Farbe seiner Gruppe, auf Wunsch auf einer Kachel.
	import { iconGroup } from '#lib/icons.ts';
	import Icon from './Icon.svelte';
	// svg: ohne HTML-Hülle, für den Einsatz innerhalb eines anderen SVG.
	let { name = 'note', size = 18, tile = false, svg = false }: { name?: string; size?: number; tile?: boolean | 'large'; svg?: boolean } = $props();
</script>

{#if svg}<g class={['bare', iconGroup(name)]}><Icon {name} {size} /></g>
{:else}<span class={['type-icon', iconGroup(name), { tile, large: tile === 'large' }]}><Icon {name} size={tile === 'large' ? 26 : tile ? 16 : size} /></span>{/if}

<style>
	.type-icon { display: inline-grid; flex: none; place-items: center; color: var(--c); }
	.bare { color: var(--c); }
	.compute { --c: var(--type-compute); }
	.net { --c: var(--type-net); }
	.store { --c: var(--type-store); }
	.doc { --c: var(--type-doc); }
	.tile { width: 26px; height: 26px; border-radius: 7px; background: color-mix(in srgb, var(--c) 15%, transparent); }
	.large { width: 48px; height: 48px; border-radius: 12px; }
</style>
