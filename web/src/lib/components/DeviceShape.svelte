<script lang="ts">
	// Gestalt eines Geräts im Netzplan, ohne Text. Steht innerhalb eines SVG.
	import { DISC, SIZE, type Look } from '#lib/graph/shapes.ts';
	import Icon from './Icon.svelte';

	interface Props {
		look: Look;
		width?: number;
		/** Höhe samt Gästen. */
		height?: number;
		icon: string;
	}
	let { look, width = SIZE[look].width, height = SIZE[look].height, icon }: Props = $props();

	const head = $derived(SIZE[look].height);
	const radius: Record<Look, number> = { internet: 8, router: 18, firewall: 3, switch: 4, ap: 8, host: 6, nas: 6, end: 8 };
	const BRICK = 15.5;
	const bricks = [0, 1, 2, 3].map((row) => `M0 ${row * BRICK}H46${(row % 2 ? [23] : [12, 34]).map((x) => `M${x} ${row * BRICK}v${BRICK}`).join('')}`).join('');
	const place: Record<Look, [x: number, y: number, size: number] | null> = {
		internet: null, router: [15, 16, 30], firewall: null, switch: [16, 9, 30], ap: [20, 17, 30], host: [15, 16, 30], nas: null, end: [DISC.x - 13, DISC.y - 13, 26]
	};
	const at = $derived(place[look]);
</script>

<g class={['shape', look]}>
	{#if look === 'internet'}
		<path class="body" d="M32 61a18 18 0 0 1-3-35 30 30 0 0 1 56-8 23 23 0 0 1 35 9 17 17 0 0 1 2 34z" />
	{:else if look === 'ap'}
		<path class="body" d="M0 {height}V44a44 44 0 0 1 44-44h{width - 88}a44 44 0 0 1 44 44v{height - 44}z" />
	{:else if look === 'end'}
		<circle class="body" cx={DISC.x} cy={DISC.y} r={DISC.r} />
	{:else}
		{#if look === 'router'}
			<path class="line thick" d="M26 3 17-16M{width - 26} 3 {width - 17}-16" />
			<circle class="solid" cx="17" cy="-17" r="3.5" /><circle class="solid" cx={width - 17} cy="-17" r="3.5" />
		{:else if look === 'switch'}
			<path class="body" d="M-9 8h{width + 18}v{head - 16}H-9z" />
			<circle class="solid" cx="-4.5" cy={head / 2} r="2" /><circle class="solid" cx={width + 4.5} cy={head / 2} r="2" />
		{/if}
		<rect class="body" {width} {height} rx={radius[look]} />
		{#if look === 'firewall'}
			<path class="solid" d="M1 1h45v{head - 2}H1z" />
			<path class="joint" d="{bricks}M46 0V{head}" />
		{:else if look === 'switch'}
			<path class="tint" d="M1 46h{width - 2}v{head - 47}H1z" />
		{:else if look === 'nas'}
			{#each [0, 1, 2, 3] as bay (bay)}
				<rect class="bay" x={11 + bay * 11} y="11" width="9" height={head - 22} rx="1.5" /><circle class="solid" cx={15.5 + bay * 11} cy={head - 17} r="1.4" />
			{/each}
		{/if}
	{/if}
	{#if height > head}
		{#if look === 'internet' || look === 'end'}<rect class="body" y={head} {width} height={height - head} rx="6" />{:else}<path class="tint" d="M1 {head}h{width - 2}v{height - head - 7}a6 6 0 0 1-6 6H7a6 6 0 0 1-6-6z" />{/if}
	{/if}
	{#if at}<g class="icon" transform="translate({at[0]} {at[1]})"><Icon name={icon} size={at[2]} /></g>{/if}
</g>

<style>
	.shape { --c: var(--plan-line); }
	.firewall { --c: var(--plan-wall); }
	.body { fill: var(--plan-face); stroke: var(--c); stroke-width: 1.5; }
	.tint { fill: var(--c); fill-opacity: 0.14; }
	.solid { fill: var(--c); }
	.line { fill: none; stroke: var(--c); stroke-width: 1.5; stroke-linecap: round; }
	.thick { stroke-width: 4; }
	.bay { fill: var(--c); fill-opacity: 0.14; stroke: var(--c); stroke-width: 1.3; }
	.joint { fill: none; stroke: var(--plan-face); stroke-width: 2.5; }
	.icon { color: var(--c); }
</style>
