<script lang="ts">
	import { placeIcons, typeIcons, uiIcons } from '#lib/icons.ts';
	let { name, size = 16 }: { name: string; size?: number } = $props();
	const small = $derived(uiIcons[name]);
	const glyph = $derived(placeIcons[name] ?? typeIcons[name] ?? typeIcons.note!);
</script>

{#if small}
	<svg viewBox="0 0 16 16" width={size} height={size} aria-hidden="true"><path d={small} /></svg>
{:else}
	<svg class="duo" viewBox="0 0 20 20" width={size} height={size} aria-hidden="true">
		{#if glyph.fill}<path class="fill" d={glyph.fill} />{/if}
		{#if glyph.line}<path d={glyph.line} />{/if}
		{#each glyph.dots ?? [] as [x, y] (`${x},${y}`)}<circle cx={x} cy={y} r="1" />{/each}
	</svg>
{/if}

<style>
	svg { flex: none; fill: none; stroke: currentColor; stroke-width: 1.3; stroke-linecap: round; stroke-linejoin: round; }
	.duo { stroke-width: 1.5; }
	.fill { fill: currentColor; fill-opacity: 0.22; }
	circle { fill: currentColor; stroke: none; }
</style>
