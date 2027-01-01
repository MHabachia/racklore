<script lang="ts">
	import { bounds, CARD, clip, wires, type Plan } from '#lib/graph/plan.ts';
	import type { Point } from '#lib/graph/graph.ts';
	import type { Station, TopologyLink } from '#lib/api/client.ts';
	import { deviceLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import Led from './Led.svelte';
	import TypeIcon from './TypeIcon.svelte';

	interface Props {
		plan: Plan;
		positions: ReadonlyMap<string, Point>;
		/** Farbe und Stärke einer Leitung. dim = tritt zurück. */
		look: (l: TopologyLink) => { color: string; width: number; dim: boolean };
		selected: string;
		link: string;
		/** Hervorgehobene Geräte; null = alle gleich. */
		focus: ReadonlySet<string> | null;
		open: ReadonlySet<string>;
		onselect: (id: string) => void;
		onlink: (id: string) => void;
		ontoggle: (id: string) => void;
		onmove: (id: string, to: Point) => void;
	}
	let { plan, positions, look, selected, link, focus, open, onselect, onlink, ontoggle, onmove }: Props = $props();

	let svg = $state<SVGSVGElement>();
	let size = $state.raw({ width: 0, height: 0 });
	let view = $state.raw({ x: 0, y: 0, k: 1 });
	let fitted = false;

	const drawn = $derived(wires(plan, positions));
	const chosenHome = $derived(plan.home.get(selected) ?? '');
	const touches = (l: TopologyLink) => plan.home.get(l.a.entryId) === chosenHome || plan.home.get(l.b.entryId) === chosenHome;
	const faded = (id: string) => focus !== null && !focus.has(id);

	const limit = (k: number) => Math.min(3, Math.max(0.05, k));
	export function fit() {
		const b = bounds(plan, positions);
		if (!size.width) return;
		// Kleine Netze nicht aufblasen, sonst wirken drei Geräte wie ein Plakat.
		const k = limit(Math.min(size.width / b.width, size.height / b.height, 1.15));
		view = { k, x: (size.width - b.width * k) / 2 - b.x * k, y: (size.height - b.height * k) / 2 - b.y * k };
	}
	export function zoom(by: number, at = { x: size.width / 2, y: size.height / 2 }) {
		const k = limit(view.k * by);
		const f = k / view.k;
		view = { k, x: at.x - (at.x - view.x) * f, y: at.y - (at.y - view.y) * f };
	}
	export function reveal(id: string) {
		const p = positions.get(plan.home.get(id) ?? '');
		if (!p) return;
		const k = Math.max(view.k, 0.8);
		view = { k, x: size.width / 2 - (p.x + CARD.width / 2) * k, y: size.height / 2 - (p.y + CARD.height / 2) * k };
	}
	/** Eigenständiges SVG: dasselbe Bild, aber mit ausgeschriebenen Farben statt Klassen. */
	export function toSvg() {
		const b = bounds(plan, positions, 24);
		const copy = svg!.cloneNode(true) as SVGSVGElement;
		const [live, plain] = [svg!.querySelectorAll('*'), copy.querySelectorAll('*')];
		const props = ['fill', 'fill-opacity', 'stroke', 'stroke-width', 'stroke-dasharray', 'stroke-linecap', 'stroke-linejoin', 'opacity', 'font-size', 'font-weight', 'text-anchor', 'paint-order'];
		plain.forEach((el, i) => {
			const style = getComputedStyle(live[i]!);
			for (const p of props) el.setAttribute(p, style.getPropertyValue(p));
			for (const name of ['class', 'style', 'role', 'tabindex', 'aria-label', 'aria-pressed']) el.removeAttribute(name);
		});
		copy.querySelectorAll('[data-hit]').forEach((el) => el.remove());
		copy.querySelector('[data-world]')!.removeAttribute('transform');
		for (const name of ['class', 'style', 'role', 'aria-label']) copy.removeAttribute(name);
		const [width, height] = [Math.ceil(b.width), Math.ceil(b.height)];
		for (const [k, v] of Object.entries({ width, height, viewBox: `${b.x} ${b.y} ${width} ${height}`, 'font-family': 'Arial, Helvetica, sans-serif' })) copy.setAttribute(k, String(v));
		const back = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
		for (const [k, v] of Object.entries({ x: b.x, y: b.y, width, height, fill: getComputedStyle(document.documentElement).getPropertyValue('--bg').trim() })) back.setAttribute(k, String(v));
		copy.prepend(back);
		return { svg: new XMLSerializer().serializeToString(copy).replaceAll('<!---->', ''), width, height };
	}

	const active = new Map<number, Point>();
	let grab: { id: string; dx: number; dy: number; from: Point; moved: boolean } | null = null;
	const local = (e: MouseEvent): Point => {
		const r = svg!.getBoundingClientRect();
		return { x: e.clientX - r.left, y: e.clientY - r.top };
	};
	function down(e: PointerEvent) {
		if (e.button) return;
		const p = local(e);
		active.set(e.pointerId, p);
		const target = e.target as Element;
		const id = target.closest('[data-card]')?.getAttribute('data-card') ?? '';
		const at = positions.get(id);
		grab = active.size > 1 ? null : { id: at ? id : '', dx: at ? (p.x - view.x) / view.k - at.x : 0, dy: at ? (p.y - view.y) / view.k - at.y : 0, from: p, moved: false };
	}
	function move(e: PointerEvent) {
		const before = active.get(e.pointerId);
		if (!before) return;
		const p = local(e);
		if (active.size === 2) {
			const other = [...active].find(([id]) => id !== e.pointerId)![1];
			const span = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y) || 1;
			zoom(span(p, other) / span(before, other), other);
		} else if (grab) {
			if (!grab.moved && Math.hypot(p.x - grab.from.x, p.y - grab.from.y) < 4) return;
			if (!grab.moved) svg!.setPointerCapture(e.pointerId); // erst jetzt, sonst verlöre die Karte ihren Klick
			grab.moved = true;
			if (grab.id) onmove(grab.id, { x: Math.round((p.x - view.x) / view.k - grab.dx), y: Math.round((p.y - view.y) / view.k - grab.dy) });
			else view = { ...view, x: view.x + p.x - before.x, y: view.y + p.y - before.y };
		}
		active.set(e.pointerId, p);
	}
	const up = (e: PointerEvent) => active.delete(e.pointerId);
	function click(e: MouseEvent) {
		const dragged = grab?.moved;
		grab = null;
		if (dragged) return;
		const target = e.target as Element;
		const of = (name: string) => target.closest(`[data-${name}]`)?.getAttribute(`data-${name}`);
		const fold = of('fold');
		const station = of('station');
		const wire = of('link');
		if (fold) ontoggle(fold);
		else if (station) onselect(station);
		else if (wire) onlink(wire);
		else onselect('');
	}
	function key(e: KeyboardEvent) {
		if (e.key !== 'Enter' && e.key !== ' ') return;
		const el = e.target as Element;
		const fold = el.getAttribute('data-fold');
		const station = el.getAttribute('data-station');
		if (!fold && !station) return;
		e.preventDefault();
		if (fold) ontoggle(fold);
		else onselect(station!);
	}
	function mount(el: SVGSVGElement) {
		const wheel = (e: WheelEvent) => {
			e.preventDefault();
			zoom(Math.exp(-e.deltaY * (e.deltaMode ? 0.05 : 0.0016)), local(e));
		};
		el.addEventListener('wheel', wheel, { passive: false });
		const observer = new ResizeObserver(([entry]) => {
			size = { width: entry!.contentRect.width, height: entry!.contentRect.height };
			if (!fitted && size.width) {
				fitted = true;
				fit();
			}
		});
		observer.observe(el);
		return () => {
			observer.disconnect();
			el.removeEventListener('wheel', wheel);
		};
	}
	const stationKind = (s: Station) => (s.deviceType ? deviceLabel(s.deviceType) : typeName(workspace.typeById.get(s.typeId)!));
	const guestsText = (n: number) => (n === 1 ? m.plan_guests_one() : m.plan_guests({ count: n }));
	const letters = (px: number, per: number) => Math.floor(px / per);
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
<svg bind:this={svg} {@attach mount} class="plan" role="group" aria-label={m.plan_label()} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onclick={click} onkeydown={key}>
	<g data-world transform="translate({view.x} {view.y}) scale({view.k})">
		{#each drawn as w (w.link.id)}
			{const l = $derived(look(w.link))}
			{const on = $derived(w.link.id === link || (!!chosenHome && touches(w.link)))}
			<path class="hit" data-hit data-link={w.link.id} d={w.path} />
			<path class={['wire', { guess: w.link.relation, wifi: w.link.medium === 'wifi' }]} data-link={w.link.id} d={w.path}
				style:stroke={l.color} stroke-width={w.link.id === link ? l.width + 3 : on ? l.width + 1 : l.width}
				opacity={on ? 1 : l.dim || (focus && !(focus.has(w.link.a.entryId) && focus.has(w.link.b.entryId))) ? 0.15 : 1} />
		{/each}
		{#each plan.cards as c (c.station.id)}
			{const p = $derived(positions.get(c.station.id)!)}
			{const s = $derived(c.station)}
			<g transform="translate({p.x} {p.y})" data-card={s.id} opacity={faded(s.id) && !c.guests.some((g) => !faded(g.station.id)) ? 0.3 : 1}>
				<g class={['card', { on: s.id === selected }]} role="button" tabindex="0" data-station={s.id} aria-pressed={s.id === selected} aria-label="{s.title}, {stationKind(s)}">
					<title>{s.title}</title>
					<rect width={CARD.width} height={c.height} rx="9" />
					<g transform="translate(11 14)"><TypeIcon name={workspace.icon(s)} svg /></g>
					<text x="38" y="20" class="name">{clip(s.title, letters(CARD.width - 60, 7.3))}</text>
					<text x="38" y="35" class="kind">{clip(stationKind(s), letters(CARD.width - 44, 5.8))}</text>
					<g transform="translate({CARD.width - 19} 10)"><Led status={s.status} svg /></g>
				</g>
				{#each c.guests as g, i (g.station.id)}
					<g class={['guest', { on: g.station.id === selected }]} transform="translate(0 {CARD.height + i * CARD.guest})" role="button" tabindex="0" data-station={g.station.id} aria-pressed={g.station.id === selected} aria-label="{g.station.title}, {stationKind(g.station)}" opacity={faded(g.station.id) ? 0.4 : 1}>
						<title>{g.station.title}</title>
						<rect x="5" y="1" width={CARD.width - 10} height={CARD.guest - 2} rx="5" />
						<g transform="translate({12 + Math.min(g.depth, 3) * 12} 5)"><TypeIcon name={workspace.icon(g.station)} size={14} svg /></g>
						<text x={31 + Math.min(g.depth, 3) * 12} y="16">{clip(g.station.title, letters(CARD.width - 56 - Math.min(g.depth, 3) * 12, 6.4))}</text>
						<g transform="translate({CARD.width - 19} 6)"><Led status={g.station.status} svg /></g>
					</g>
				{/each}
				{#if c.folded || (open.has(s.id) && c.guests.length)}
					<g class="fold" transform="translate(0 {CARD.height + c.guests.length * CARD.guest})" role="button" tabindex="0" data-fold={s.id} aria-label={m.plan_guests_of({ title: s.title })} aria-expanded={open.has(s.id)}>
						<rect x="5" y="0" width={CARD.width - 10} height={CARD.guest - 4} rx="5" />
						<g transform="translate(13 4) {open.has(s.id) ? 'rotate(-90 6 6)' : 'rotate(90 6 6)'}"><Icon name="chevron" size={12} /></g>
						<text x="31" y="14">{open.has(s.id) ? m.plan_guests_hide() : guestsText(c.folded)}</text>
					</g>
				{/if}
			</g>
		{/each}
		{#if selected || link}
			{#each drawn.filter((w) => w.link.id === link || (chosenHome && touches(w.link) && drawn.length < 400)) as w (w.link.id)}
				{const text = $derived([w.link.a.port, w.link.b.port].some(Boolean) ? `${w.link.a.port || '?'} – ${w.link.b.port || '?'}` : '')}
				{#if text}<text class="ports" x={w.label.x} y={w.label.y - 4}>{clip(text, 26)}</text>{/if}
			{/each}
		{/if}
	</g>
</svg>

<style>
	.plan { position: absolute; inset: 0; width: 100%; height: 100%; cursor: grab; touch-action: none; user-select: none; }
	.plan:active { cursor: grabbing; }
	.wire, .hit { fill: none; cursor: pointer; }
	.wire { stroke-linejoin: round; }
	.wire.wifi { stroke-dasharray: 2 5; stroke-linecap: round; }
	.wire.guess { stroke-dasharray: 7 5; }
	.hit { stroke: transparent; stroke-width: 12; }
	text { fill: var(--text); font-size: 12px; pointer-events: none; }
	.name { font-size: 13px; font-weight: 600; }
	.kind { fill: var(--muted); font-size: 11px; }
	.card, .guest, .fold { cursor: pointer; outline: none; }
	.card > rect { fill: var(--panel); stroke: var(--control); stroke-width: 1; }
	.card:hover > rect { fill: var(--raised); }
	.card.on > rect { stroke: var(--accent); stroke-width: 2.5; }
	.guest > rect, .fold > rect { fill: transparent; stroke: none; }
	.guest:hover > rect, .fold:hover > rect { fill: var(--raised); }
	.guest.on > rect { stroke: var(--accent); stroke-width: 2; }
	:is(.card, .guest, .fold):focus-visible > rect { stroke: var(--accent); stroke-width: 3; }
	.fold { color: var(--muted); }
	.fold text { fill: var(--muted); font-size: 11.5px; }
	.ports { stroke: var(--bg); stroke-width: 4; paint-order: stroke; font-size: 11.5px; font-weight: 600; text-anchor: middle; }
</style>
