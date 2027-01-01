<script lang="ts">
	import type { Rack, Slot } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import Led from './Led.svelte';
	import PlacementDialog from './PlacementDialog.svelte';

	let { racks, all = racks, onchanged }: { racks: Rack[]; all?: Rack[]; onchanged?: () => void } = $props();
	let editing = $state.raw<{ rackId: string; slot?: Slot; unit?: number } | null>(null);
	const canMount = $derived(!!onchanged && workspace.nodes.some((n) => n.kind === 'entry' && n.canEdit));

	const on = (r: Rack, face: 'front' | 'rear') => r.slots.filter((s) => s.face === face || s.face === 'both');
	function used(r: Rack): number {
		const units = new Set<number>();
		for (const s of r.slots) for (let u = s.unit; u < s.unit + s.height; u++) units.add(u);
		return units.size;
	}
	/** Eine Einheit im SVG sind 24 Pixel; unten ist 1, wie am echten Rack. */
	const U = 24;
</script>

<div class="racks">
	{#each racks as r (r.entry.id)}
		<section>
			<h2><a href={nodeHref(r.entry)}>{r.entry.title}</a></h2>
			<p class="muted">{m.rack_units({ used: used(r), total: r.units })}{#if r.location}, {r.location}{/if}</p>
			<div class="faces">
				{#each ['front', 'rear'] as const as face (face)}
					{const slots = $derived(on(r, face))}
					{#if face === 'front' || r.slots.some((s) => s.face !== 'front')}
						<div>
							<h3 class="muted">{face === 'front' ? m.rack_face_front() : m.rack_face_rear()}</h3>
							<ol class="rack" {@attach (el) => { el.style.gridTemplateRows = `repeat(${r.units}, ${U}px)`; }}>
								{#each { length: r.units } as _, i (i)}
									{const unit = $derived(r.units - i)}
									<li class="unit" aria-hidden="true" {@attach (el) => { el.style.gridRow = String(i + 1); }}>{unit}</li>
									{#if canMount && !slots.some((s) => unit >= s.unit && unit < s.unit + s.height)}
										<li class="free" {@attach (el) => { el.style.gridRow = String(i + 1); }}><button onclick={() => (editing = { rackId: r.entry.id, unit })} aria-label="{m.rack_place()}, {m.rack_position({ unit, height: 1 })}"><Icon name="plus" size={12} /></button></li>
									{/if}
								{/each}
								{#each slots as s (s.unit)}
									<li class={['slot', { hidden: !s.entry }]} {@attach (el) => { el.style.gridRow = `${r.units - s.unit - s.height + 2} / span ${s.height}`; }}>
										{#if s.entry}
											<Led status={s.entry.status} />
											<a href={nodeHref(s.entry)}>{s.entry.title}</a>
											{#if s.canEdit && onchanged}<button class="icon" onclick={() => (editing = { rackId: r.entry.id, slot: s })} aria-label="{s.entry.title}: {m.move()}"><Icon name="swap" size={13} /></button>{/if}
										{:else}<span class="muted">{m.rack_hidden()}</span>{/if}
									</li>
								{/each}
							</ol>
						</div>
					{/if}
				{/each}
			</div>
		</section>
	{/each}
</div>
{#if editing}
	<PlacementDialog racks={all} rackId={editing.rackId} device={editing.slot?.entry?.id} placement={editing.slot ?? { unit: editing.unit ?? 1, height: 1, face: 'front' }} onclose={() => (editing = null)} onsaved={() => onchanged?.()} />
{/if}

<style>
	.racks { display: flex; flex-wrap: wrap; gap: 28px; }
	.faces { display: flex; flex-wrap: wrap; gap: 18px; margin-top: 10px; }
	h3 { margin-bottom: 4px; font-size: 12.5px; font-weight: 400; }
	h2 a { text-decoration: none; }
	/* Zwei Holme mit Löchern, dazwischen die Einschübe. */
	.rack { display: grid; grid-template-columns: 30px minmax(230px, 340px); margin: 0; padding: 6px 12px 6px 0; border: 1px solid var(--line); border-radius: 12px; background: var(--panel); list-style: none; }
	.unit { grid-column: 1; align-self: center; padding-right: 7px; color: var(--muted); font: 11px var(--mono); text-align: right; }
	.free { grid-column: 2; border-bottom: 1px dotted var(--line); }
	.free button { width: 100%; min-height: 100%; height: 100%; padding: 0; border: 0; opacity: 0; }
	.free button:is(:hover, :focus-visible) { opacity: 1; }
	.slot { grid-column: 2; display: flex; align-items: center; gap: 8px; min-width: 0; margin: 1.5px 0; padding: 0 4px 0 11px; border: 1px solid transparent; border-radius: 5px; background: var(--raised); }
	.slot a { flex: 1; overflow: hidden; text-decoration: none; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; font-weight: 500; }
	.slot a:hover { text-decoration: underline; }
	.slot button { min-height: 20px; height: 20px; width: 22px; }
	.slot.hidden { border: 1px dashed var(--control); background: none; font-size: 12.5px; }
</style>
