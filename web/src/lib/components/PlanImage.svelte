<script lang="ts">
	import { tick } from 'svelte';
	import type { Topology } from '#lib/api/client.ts';
	import { buildPlan, place } from '#lib/graph/plan.ts';
	import { vlanWiring } from '#lib/graph/wiring.ts';
	import { m } from '#lib/paraglide/messages.js';
	import NetPlan from './NetPlan.svelte';

	/** Der Netzplan als Bild, das sich der Breite des Papiers anpasst. */
	let { data }: { data: Topology } = $props();
	const MANY = 300; // darüber blieben Gäste auf einer Seite unlesbar klein

	const plan = $derived(buildPlan(data.stations, data.links, new Set(data.stations.length > MANY ? [] : data.stations.map((s) => s.id))));
	const positions = $derived(place(plan, new Map(data.stations.flatMap((s) => (s.x === undefined || s.y === undefined ? [] : [[s.id, { x: s.x, y: s.y }] as const])))));
	const wiring = $derived(vlanWiring(data.vlans, data.links));
	let drawing = $state<NetPlan>();
	let image = $state('');

	$effect(() => {
		void plan;
		let current = true;
		image = '';
		void tick().then(() => {
			if (current && drawing) image = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(drawing.toSvg().svg)}`;
		});
		return () => (current = false);
	});
	const nothing = () => {};
</script>

{#if image}
	<img src={image} alt={m.plan_label()} />
	<ul>{#each wiring.legend as x (x.text)}<li><svg viewBox="0 0 26 8" width="26" height="8" aria-hidden="true"><path d="M0 4h26" style:stroke={x.color} stroke-width={x.wide ? 4 : 2.5} /></svg>{x.text}</li>{/each}</ul>
{:else}
	<!-- Nur als Vorlage für das Bild. -->
	<div class="stage" aria-hidden="true" inert>
		<NetPlan bind:this={drawing} {plan} {positions} look={(l) => ({ ...wiring.look(l), dim: false })} selected="" link="" focus={null} open={new Set()} onselect={nothing} onlink={nothing} ontoggle={nothing} onmove={nothing} />
	</div>
{/if}

<style>
	.stage { position: fixed; top: 0; left: -2000px; width: 1000px; height: 700px; overflow: hidden; }
	img { display: block; max-width: 100%; max-height: 180mm; margin: 0 auto 8px; }
	ul { display: flex; flex-wrap: wrap; gap: 2px 18px; margin-bottom: 14px; font-size: 12.5px; }
	li { display: flex; align-items: center; gap: 8px; }
</style>
