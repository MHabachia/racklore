<script lang="ts">
	import { GRID, inside, snap } from '#lib/graph/arrange.ts';
	import { bounds, bundleKey, clip, wires, type Box, type Card, type Plan } from '#lib/graph/plan.ts';
	import { DISC, jackWidth, ROWS, type Look } from '#lib/graph/shapes.ts';
	import type { LinkLook } from '#lib/graph/wiring.ts';
	import type { Point } from '#lib/graph/graph.ts';
	import type { Station, TopologyLink } from '#lib/api/client.ts';
	import { deviceLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { typing } from '#lib/shortcuts.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import DeviceShape from './DeviceShape.svelte';
	import Icon from './Icon.svelte';
	import Led from './Led.svelte';

	interface Props {
		plan: Plan;
		positions: ReadonlyMap<string, Point>;
		/** Aussehen einer Leitung. dim = tritt zurück. */
		look: (l: TopologyLink) => LinkLook;
		selected: string;
		link: string;
		/** Hervorgehobene Geräte; null = alle gleich. */
		focus: ReadonlySet<string> | null;
		/** Gerätearten, die zurücktreten. */
		off?: ReadonlySet<Look>;
		open: ReadonlySet<string>;
		onselect: (id: string) => void;
		onlink: (id: string) => void;
		ontoggle: (id: string) => void;
		/** Neue Plätze während des Ziehens. Mit onsettle ist die Bewegung zu Ende. */
		onmove?: (to: Map<string, Point>) => void;
		onsettle?: () => void;
		/** Mehrfachauswahl. */
		marked?: ReadonlySet<string>;
		/** hand: Ziehen verschiebt die Ansicht. select: Ziehen auf der freien Fläche markiert, Antippen mit dem Finger wählt dazu. */
		tool?: 'select' | 'hand';
		onmark?: (ids: readonly string[], how: 'toggle' | 'add' | 'set') => void;
		/** Fehlen beide, ist der Plan nur ein Bild. Zieht jemand eine Linie von einem Gerät zum anderen. at = Stelle im Fenster. */
		onconnect?: (from: string, to: string, at: Point) => void;
		/** Menü für ein Gerät, eine Leitung oder die freie Fläche (beides leer). */
		onmenu?: (on: { station: string; link: string }, at: Point) => void;
	}
	let { plan, positions, look, selected, link, focus, off = new Set(), open, onselect, onlink, ontoggle, onmove, onsettle, marked = new Set(), tool = 'select', onmark, onconnect, onmenu }: Props = $props();

	const uid = $props.id();
	let svg = $state<SVGSVGElement>();
	let size = $state.raw({ width: 0, height: 0 });
	let view = $state.raw({ x: 0, y: 0, k: 1 });
	/** Wer den Ausschnitt selbst gewählt hat, behält ihn, auch wenn sich die Fläche ändert. */
	let own = false;

	const drawn = $derived(wires(plan, positions));
	const chosenHome = $derived(plan.home.get(selected) ?? '');
	const touches = (l: TopologyLink) => plan.home.get(l.a.entryId) === chosenHome || plan.home.get(l.b.entryId) === chosenHome;
	const movers = $derived(new Set([...marked].map((id) => plan.home.get(id)).filter((id) => id !== undefined)));
	const faded = (id: string) => focus !== null && !focus.has(id);
	const shade = (c: Card) => (off.has(c.look) ? 0.16 : faded(c.station.id) && !c.guests.some((g) => !faded(g.station.id)) ? 0.3 : 1);
	const lookAt = $derived(new Map(plan.cards.map((c) => [c.station.id, c.look])));
	const pale = (l: TopologyLink) => (focus && !(focus.has(l.a.entryId) && focus.has(l.b.entryId))) || [l.a, l.b].some((e) => off.has(lookAt.get(plan.home.get(e.entryId)!)!));
	const lines = $derived(drawn.map((w) => {
		const l = look(w.link);
		const on = w.link.id === link || (!!chosenHome && touches(w.link));
		return { ...w, ...l, opacity: !on && (l.dim || pale(w.link)) ? 0.15 : 1, on };
	}));

	/** Platz für Werkzeuge und Knöpfe. Darunter wäre eine Karte weder anzuklicken noch als Ziel zu treffen. */
	const WIDE = 700;
	const room = $derived(onmenu ? { left: size.width >= WIDE ? 62 : 0, bottom: 54 } : { left: 0, bottom: 0 });
	/** Weiter entfernt wären Schilder und Buchsen nur noch Flecken. */
	const far = $derived(view.k < 0.42);
	const limit = (k: number) => Math.min(3, Math.max(0.05, k));
	export function fit() {
		const b = bounds(plan, positions);
		if (!size.width) return;
		own = false;
		// Kleine Netze nicht aufblasen, sonst wirken drei Geräte wie ein Plakat.
		const [width, height] = [Math.max(1, size.width - room.left), Math.max(1, size.height - room.bottom)];
		const k = limit(Math.min(width / b.width, height / b.height, 1.15));
		view = { k, x: room.left + (width - b.width * k) / 2 - b.x * k, y: (height - b.height * k) / 2 - b.y * k };
	}
	export function zoom(by: number, at = { x: size.width / 2, y: size.height / 2 }) {
		const k = limit(view.k * by);
		const f = k / view.k;
		own = true;
		view = { k, x: at.x - (at.x - view.x) * f, y: at.y - (at.y - view.y) * f };
	}
	export function reveal(id: string) {
		const c = plan.cards.find((card) => card.station.id === plan.home.get(id));
		if (!c) return;
		const p = positions.get(c.station.id)!;
		const k = Math.max(view.k, 0.8);
		own = true;
		view = { k, x: size.width / 2 - (p.x + c.width / 2) * k, y: size.height / 2 - (p.y + c.head / 2) * k };
	}
	/** Stelle im Fenster → Stelle im Plan. */
	export const spot = (at: Point) => world(local({ clientX: at.x, clientY: at.y }));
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
	/** Linie, die gerade gezogen wird. Die Punkte liegen in den Maßen des Plans. */
	let pull = $state.raw<{ from: string; start: Point; end: Point; target: string } | null>(null);
	/** Der Rest dieser Berührung ist erledigt: kein Verschieben, kein Klick. */
	let spent = false;
	let hold: ReturnType<typeof setTimeout> | undefined;
	/** Auswahlrahmen, in den Maßen des Plans. */
	let band = $state.raw<{ start: Point; end: Point } | null>(null);
	let grab: { id: string; from: Point; moved: boolean; banding: boolean; add: boolean; pan: boolean; origin: Map<string, Point> } | null = null;
	const local = (e: Pick<MouseEvent, 'clientX' | 'clientY'>): Point => {
		const r = svg!.getBoundingClientRect();
		return { x: e.clientX - r.left, y: e.clientY - r.top };
	};
	const world = (p: Point): Point => ({ x: (p.x - view.x) / view.k, y: (p.y - view.y) / view.k });
	const named = (el: Element | null, name: string) => el?.closest(`[data-${name}]`)?.getAttribute(`data-${name}`) ?? '';
	const boxOf = ({ start, end }: { start: Point; end: Point }): Box => ({ x: Math.min(start.x, end.x), y: Math.min(start.y, end.y), width: Math.abs(end.x - start.x), height: Math.abs(end.y - start.y) });
	function stop() {
		clearTimeout(hold);
		if (grab?.moved && grab.id) onsettle?.();
		active.clear();
		grab = pull = band = null;
		spent = true;
	}
	function menu(el: Element, at: Point) {
		if (!onmenu) return;
		stop();
		const station = named(el, 'station') || named(el, 'fold').replace(/^bundle:/, '');
		onmenu({ station, link: station ? '' : named(el, 'link') }, at);
	}
	const shift = (origin: ReadonlyMap<string, Point>, by: Point) => onmove?.(new Map([...origin].map(([id, p]) => [id, { x: p.x + by.x, y: p.y + by.y }])));
	/** Leertaste gehalten: Ziehen verschiebt die Ansicht, egal was darunter liegt. */
	let space = $state(false);
	let panned = false;
	let finger = false;
	function down(e: PointerEvent) {
		if (e.button > 1) return;
		finger = e.pointerType === 'touch';
		const pan = e.button === 1 || space || (tool === 'hand' && !finger);
		if (e.button === 1) e.preventDefault(); // sonst rollt Windows die Seite
		const p = local(e);
		spent = false;
		clearTimeout(hold);
		active.set(e.pointerId, p);
		const target = e.target as Element;
		if (active.size > 1) {
			if (grab?.moved && grab.id) onsettle?.();
			pull = band = null;
		}
		const from = active.size === 1 && !pan ? named(target, 'handle') : '';
		if (from) {
			grab = null;
			pull = { from, start: world(p), end: world(p), target: '' };
			svg!.setPointerCapture(e.pointerId);
			return;
		}
		// Safari auf dem iPhone meldet langes Drücken nicht als Rechtsklick.
		if (e.pointerType === 'touch' && active.size === 1) hold = setTimeout(() => menu(target, { x: e.clientX, y: e.clientY }), 550);
		const id = target.closest('[data-card]')?.getAttribute('data-card') ?? '';
		const banding = !!onmark && !pan && (e.shiftKey || (!id && !(finger && tool === 'hand')));
		const group = movers.has(id) ? [...movers] : id ? [id] : [];
		grab = active.size > 1 ? null : { id: banding || pan ? '' : id, from: p, moved: false, banding, add: e.shiftKey, pan, origin: new Map(group.map((m) => [m, positions.get(m)!])) };
	}
	function move(e: PointerEvent) {
		const before = active.get(e.pointerId);
		if (!before) return;
		const p = local(e);
		if (pull) {
			const over = named(document.elementFromPoint(e.clientX, e.clientY), 'station');
			pull = { ...pull, end: world(p), target: over === pull.from ? '' : over };
			return;
		}
		if (spent) return;
		if (active.size === 2) {
			const other = [...active].find(([id]) => id !== e.pointerId)![1];
			const span = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y) || 1;
			zoom(span(p, other) / span(before, other), other);
		} else if (grab) {
			if (!grab.moved && Math.hypot(p.x - grab.from.x, p.y - grab.from.y) < 4) return;
			clearTimeout(hold);
			if (!grab.moved) svg!.setPointerCapture(e.pointerId); // erst jetzt, sonst verlöre die Karte ihren Klick
			grab.moved = true;
			if (grab.banding) band = { start: world(grab.from), end: world(p) };
			else if (grab.id) {
				const own = grab.origin.get(grab.id)!;
				const raw = { x: Math.round(own.x + (p.x - grab.from.x) / view.k), y: Math.round(own.y + (p.y - grab.from.y) / view.k) };
				const to = e.altKey ? raw : snap(raw);
				shift(grab.origin, { x: to.x - own.x, y: to.y - own.y });
			}
			else {
				panned = own = true;
				view = { ...view, x: view.x + p.x - before.x, y: view.y + p.y - before.y };
			}
		}
		active.set(e.pointerId, p);
	}
	function up(e: PointerEvent) {
		clearTimeout(hold);
		active.delete(e.pointerId);
		if (band) {
			const box = boxOf(band);
			const how = grab?.add ? 'add' : 'set';
			stop();
			if (e.type === 'pointerup') onmark?.(inside(plan, positions, box), how);
			return;
		}
		if (grab?.moved && grab.id) onsettle?.();
		if (!pull) return;
		const { from, target } = pull;
		stop();
		if (target && e.type === 'pointerup') onconnect?.(from, target, { x: e.clientX, y: e.clientY });
	}
	function context(e: MouseEvent) {
		if (!onmenu) return;
		e.preventDefault();
		if (pull) return;
		menu(e.target as Element, { x: e.clientX, y: e.clientY });
	}
	function click(e: MouseEvent) {
		if (spent) {
			spent = false;
			return;
		}
		const dragged = grab?.moved;
		grab = null;
		if (dragged) return;
		const target = e.target as Element;
		const of = (name: string) => target.closest(`[data-${name}]`)?.getAttribute(`data-${name}`);
		const fold = of('fold');
		const station = of('station');
		const wire = of('link');
		if (fold) ontoggle(fold);
		else if (onmark && (e.shiftKey || (finger && tool === 'select'))) {
			if (station) onmark([station], 'toggle');
		} else if (station) onselect(station);
		else if (wire) onlink(wire);
		else onselect('');
	}
	function key(e: KeyboardEvent) {
		if (onmenu && (e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey))) {
			e.preventDefault();
			const el = e.target as Element;
			const box = el.getBoundingClientRect();
			menu(el, el === svg ? { x: box.left + 20, y: box.top + 20 } : { x: box.left + 20, y: box.bottom });
			return;
		}
		if (e.key !== 'Enter') return;
		e.preventDefault();
		press(e);
	}
	function press(e: KeyboardEvent) {
		const el = e.target as Element;
		const fold = el.getAttribute('data-fold');
		const station = el.getAttribute('data-station');
		if (fold) ontoggle(fold);
		else if (station && onmark && e.shiftKey) onmark([station], 'toggle');
		else if (station) onselect(station);
	}
	let nudged = false;
	const ways: Record<string, Point> = { ArrowLeft: { x: -1, y: 0 }, ArrowRight: { x: 1, y: 0 }, ArrowUp: { x: 0, y: -1 }, ArrowDown: { x: 0, y: 1 } };
	/** Gilt im ganzen Fenster: Nach dem Auswahlrahmen liegt der Fokus nicht auf einer Karte, sondern auf einem Bereich darum. */
	function windowKey(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			if (pull || band) stop();
			else if (marked.size && !typing(e.target) && !document.querySelector(':popover-open')) onmark?.([], 'set');
			return;
		}
		const way = ways[e.key];
		const el = e.target as Element;
		if (typing(el) || !(el.contains(svg!) || svg!.contains(el))) return;
		if (e.key === ' ' && onmenu) {
			e.preventDefault();
			if (!e.repeat) panned = false;
			space = true;
			return;
		}
		if (!way || !onmove || !onsettle || e.ctrlKey || e.metaKey || grab) return;
		const ids = movers.size ? [...movers] : [el.closest('[data-card]')?.getAttribute('data-card') ?? ''];
		const origin = new Map(ids.flatMap((id) => (positions.has(id) ? [[id, positions.get(id)!] as const] : [])));
		if (!origin.size) return;
		e.preventDefault();
		const step = e.altKey ? 1 : GRID;
		nudged = true;
		shift(origin, { x: way.x * step, y: way.y * step });
	}
	function windowKeyUp(e: KeyboardEvent) {
		if (e.key === ' ' && space) {
			space = false;
			if (!panned) press(e); // kurz gedrückt ist es der Klick auf das Gerät im Fokus
			return;
		}
		if (!nudged || !(e.key in ways)) return;
		nudged = false;
		onsettle?.();
	}
	function mount(el: SVGSVGElement) {
		const wheel = (e: WheelEvent) => {
			e.preventDefault();
			const line = e.deltaMode ? 16 : 1;
			// Zwei Finger auseinander meldet der Browser als Mausrad mit Strg.
			if (e.ctrlKey || e.metaKey) return zoom(Math.exp(-Math.max(-60, Math.min(60, e.deltaY * line)) * 0.006), local(e));
			const [dx, dy] = e.shiftKey && !e.deltaX ? [e.deltaY, 0] : [e.deltaX, e.deltaY];
			own = true;
			view = { ...view, x: view.x - dx * line, y: view.y - dy * line };
		};
		el.addEventListener('wheel', wheel, { passive: false });
		const observer = new ResizeObserver(([entry]) => {
			size = { width: entry!.contentRect.width, height: entry!.contentRect.height };
			if (!own && !grab) fit();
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
	/** Platz und Länge des Namens je Gestalt. */
	const nameAt = (c: Card) => {
		if (c.look === 'end') return { x: DISC.x, y: 59, limit: 14, middle: true };
		if (c.look === 'internet') return { x: 76, y: 38, limit: 11, middle: true };
		const x = c.look === 'nas' || c.look === 'ap' ? 64 : 58;
		return { x, y: c.look === 'switch' ? 21 : c.look === 'nas' ? 31 : 27, limit: letters(c.width - x - (c.look === 'ap' ? 38 : 30), 7.9), middle: false };
	};
	const lampAt = (c: Card) => (c.look === 'end' ? { x: DISC.x + 12, y: 0 } : c.look === 'internet' ? { x: 106, y: 20 } : { x: c.width - (c.look === 'ap' ? 36 : 26), y: 15 });
	const LAMPS = 8;
	const PLUG = 'M2 2h8v5H8v3H4V7H2zM4.500 2v2M7.500 2v2';
	const WAVES = 'M1 4.500c3-3 7-3 10 0M3 7c2-1.800 4-1.800 6 0M6 9.700v.1';
	const chip = (text: string) => Math.max(22, text.length * 6.5 + 9);
	const tagWidth = (l: LinkLook) => 22 + l.vlans.reduce((sum, v) => sum + chip(v.text) + 2, 0) + (l.way === 'unknown' ? 12 : 0);

	// Übersicht unten rechts, sobald nicht alles im Bild ist.
	const whole = $derived(bounds(plan, positions));
	const seen = $derived({ x: -view.x / view.k, y: -view.y / view.k, width: size.width / view.k, height: size.height / view.k });
	const mini = $derived(!!onmenu && size.width >= WIDE && (whole.x + 30 < seen.x || whole.y + 30 < seen.y || whole.x + whole.width - 30 > seen.x + seen.width || whole.y + whole.height - 30 > seen.y + seen.height));
	function jump(e: PointerEvent & { currentTarget: SVGSVGElement }) {
		if (!(e.buttons & 1)) return;
		e.currentTarget.setPointerCapture(e.pointerId);
		const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(e.currentTarget.getScreenCTM()!.inverse());
		own = true;
		view = { ...view, x: size.width / 2 - p.x * view.k, y: size.height / 2 - p.y * view.k };
	}
</script>

<svelte:window onkeydown={windowKey} onkeyup={windowKeyUp} onblur={() => (space = false)} />

<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
<svg bind:this={svg} {@attach mount} class={['plan', { pulling: pull, hand: space || tool === 'hand' || !onmenu, far }]} role="group" aria-label={m.plan_label()} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onclick={click} oncontextmenu={context} onkeydown={key}>
	{#if onmenu}
		<defs><pattern id="{uid}-dots" width="24" height="24" patternUnits="userSpaceOnUse" patternTransform="translate({view.x} {view.y}) scale({view.k})"><circle class="dot" cx="1" cy="1" r="1" /></pattern></defs>
		{#if !far}<rect data-hit width="100%" height="100%" fill="url(#{uid}-dots)" />{/if}
	{/if}
	<g data-world transform="translate({view.x} {view.y}) scale({view.k})">
		{#each lines as w (w.link.id)}
			<path class="hit" data-hit data-link={w.link.id} d={w.path(0)} />
			<g class={['wire', w.way, { many: w.stripes.length > 1, on: w.on, chosen: w.link.id === link }]} data-link={w.link.id} opacity={w.opacity}>
				{#if w.link.id === link}<path class="glow" data-hit d={w.path(0)} stroke-width={w.stripes.length * 3.5 + 7} />{/if}
				{#each w.stripes as x, i (i)}<path d={w.path((i - (w.stripes.length - 1) / 2) * 3.5)} style:stroke={x.color} opacity={x.pale ? 0.25 : 1} />{/each}
			</g>
		{/each}
		{#each plan.cards as c (c.station.id)}
			{const p = $derived(positions.get(c.station.id)!)}
			{const s = $derived(c.station)}
			{const name = $derived(nameAt(c))}
			{const lamp = $derived(lampAt(c))}
			<g transform="translate({p.x} {p.y})" data-card={s.id} data-look={c.look} opacity={shade(c)}>
				<g class={['card', { on: s.id === selected, marked: marked.has(s.id), from: s.id === pull?.from, target: s.id === pull?.target, middle: name.middle, small: c.look === 'end' }]} role="button" tabindex="0" data-station={s.id} aria-pressed={s.id === selected || marked.has(s.id)} aria-label="{s.title}, {stationKind(s)}">
					{#if s.title.length > name.limit}<title>{s.title}</title>{/if}
					<rect class="area" data-hit width={c.width} height={c.height} />
					<DeviceShape look={c.look} width={c.width} height={c.height} icon={workspace.icon(s)} />
					<text x={name.x} y={name.y} class="name">{clip(s.title, name.limit)}</text>
					{' '}
					<text x={name.x} y={name.y + (name.middle ? 14 : 16)} class="kind">{clip(stationKind(s), name.middle ? 17 : letters(c.width - name.x - 12, 6))}</text>
					<g transform="translate({lamp.x} {lamp.y})"><Led status={s.status} svg /></g>
					<rect class="halo" data-hit x="-6" y="-6" width={c.width + 12} height={c.height + 12} rx="14" />
					{#if onconnect && s.canEdit}{@render handle(s.id, c.look === 'end' ? DISC.x + DISC.r + 12 : c.width + (c.look === 'switch' ? 9 : 0), c.look === 'end' ? DISC.y : c.head / 2)}{/if}
				</g>
				{#each c.guests as g, i (g.station.id)}
					{const inset = $derived(Math.min(g.depth, 3) * 12)}
					<g class={['guest', { on: g.station.id === selected, marked: marked.has(g.station.id), from: g.station.id === pull?.from, target: g.station.id === pull?.target }]} transform="translate(0 {c.head + i * ROWS.guest})" role="button" tabindex="0" data-station={g.station.id} aria-pressed={g.station.id === selected || marked.has(g.station.id)} aria-label="{g.station.title}, {stationKind(g.station)}" opacity={faded(g.station.id) ? 0.4 : 1}>
						<title>{g.station.title}</title>
						<rect class="row" x="5" y="1" width={c.width - 10} height={ROWS.guest - 2} rx="5" />
						<g class="mark" transform="translate({14 + inset} 5)"><Icon name={workspace.icon(g.station)} size={14} /></g>
						<text x={34 + inset} y="16">{clip(g.station.title, letters(c.width - 62 - inset, 6.5))}</text>
						<g transform="translate({c.width - 26} 6)"><Led status={g.station.status} svg /></g>
						{#if onconnect && g.station.canEdit}{@render handle(g.station.id, c.width, ROWS.guest / 2)}{/if}
					</g>
				{/each}
				{#if c.folded || (open.has(s.id) && c.guests.length)}{@render fold(c, s.id, c.height - (c.bundle ? 2 : 1) * ROWS.fold, m.plan_guests_of({ title: s.title }), m.plan_guests_hide(), guestsText(c.folded), c.lamps)}{/if}
				{#if c.bundle}{@render fold(c, bundleKey(s.id), c.height - ROWS.fold, m.plan_bundle_of({ title: s.title }), m.plan_bundle_hide(), m.plan_bundle({ count: c.bundle }), [])}{/if}
			</g>
		{/each}
		<g class="labels">
			{#each lines as w (w.link.id)}
				{const width = $derived(tagWidth(w))}
				{const color = $derived(w.vlans.length === 1 ? w.vlans[0]!.color : 'var(--plan-line)')}
				<g opacity={w.opacity} data-tag={w.link.id}>
					{#each w.jacks as j, i (i)}
						{#if j.text}<rect class="jack" x={j.x - jackWidth(j.text) / 2} y={j.y - 9} width={jackWidth(j.text)} height="18" rx="3" style:stroke={color} /><text x={j.x} y={j.y + 4}>{j.text}</text>
						{:else if !w.tag.right || !i}<rect class="jack" x={j.x - 4} y={j.y - 4} width="8" height="8" rx="2" style:stroke={color} />{/if}
					{/each}
					<g transform="translate({w.tag.x - (w.tag.right ? width : width / 2)} {w.tag.y - 10})">
						<rect class="jack" {width} height="20" rx={w.way === 'wifi' ? 10 : 4} style:stroke={color} />
						<path class="sign" d={w.way === 'wifi' ? WAVES : PLUG} transform="translate(5 4)" />
						{#if w.way === 'unknown'}<text x="25" y="14">?</text>{/if}
						{#each w.vlans as v, i (i)}
							{const x = $derived((w.way === 'unknown' ? 32 : 20) + w.vlans.slice(0, i).reduce((sum, o) => sum + chip(o.text) + 2, 0))}
							<g opacity={v.pale ? 0.35 : 1}><rect {x} y="3" width={chip(v.text)} height="14" rx={w.way === 'wifi' ? 7 : 2} style:fill={v.color} /><text class="inverse" x={x + chip(v.text) / 2} y="14">{v.text}</text></g>
						{/each}
					</g>
				</g>
			{/each}
		</g>
		{#if band}{const b = $derived(boxOf(band))}<rect class="band" data-hit x={b.x} y={b.y} width={b.width} height={b.height} />{/if}
		{#if pull}<path class="pull" data-hit d="M{pull.start.x} {pull.start.y}L{pull.end.x} {pull.end.y}" />{/if}
	</g>
</svg>

{#if mini}
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<svg class="mini" viewBox="{whole.x} {whole.y} {whole.width} {whole.height}" aria-hidden="true" onpointerdown={jump} onpointermove={jump}>
		{#each plan.cards as c (c.station.id)}
			{const p = $derived(positions.get(c.station.id)!)}
			<rect class={{ wall: c.look === 'firewall', picked: marked.has(c.station.id) || c.station.id === selected }} x={p.x} y={p.y} width={c.width} height={c.height} rx="10" />
		{/each}
		<rect class="window" x={seen.x} y={seen.y} width={seen.width} height={seen.height} />
	</svg>
{/if}

{#snippet fold(c: Card, key: string, y: number, label: string, hide: string, show: string, lamps: readonly string[])}
	<g class="fold" transform="translate(0 {y})" role="button" tabindex="0" data-fold={key} aria-label="{open.has(key) ? hide : show}, {label}" aria-expanded={open.has(key)}>
		<rect class="row" x="5" y="3" width={c.width - 10} height={ROWS.fold - 7} rx="5" />
		{#if !open.has(key)}{#each lamps.slice(0, LAMPS) as status, i (i)}<g transform="translate({12 + i * 12} 9) scale(.9)"><Led {status} svg /></g>{/each}{/if}
		<text x={open.has(key) || !lamps.length ? 14 : 20 + Math.min(lamps.length, LAMPS) * 12} y="19">{open.has(key) ? hide : show}</text>
		<g transform="translate({c.width - 26} 9) {open.has(key) ? 'rotate(-90 6 6)' : 'rotate(90 6 6)'}"><Icon name="chevron" size={12} /></g>
	</g>
{/snippet}

{#snippet handle(id: string, x: number, y: number)}
	<g class="handle" data-hit data-handle={id} transform="translate({x} {y})" aria-hidden="true"><circle class="reach" r="13" /><circle r="6" /><path d="M-3 0h6M0-3v6" /></g>
{/snippet}

<style>
	.plan { position: absolute; inset: 0; width: 100%; height: 100%; touch-action: none; user-select: none; }
	.plan.hand, .plan.hand :global(*) { cursor: grab; }
	.plan.hand:active, .plan.hand:active :global(*) { cursor: grabbing; }
	.dot { fill: var(--plan-dot); }
	.wire, .hit { fill: none; cursor: pointer; }
	.wire path { stroke-width: 3; stroke-linejoin: round; }
	.wire.many path { stroke-width: 3.5; }
	.wire.on path { stroke-width: 4.5; }
	.wire.many.on path { stroke-width: 3.5; }
	.wire.wifi path { stroke-width: 4.5; stroke-dasharray: 0.1 8; stroke-linecap: round; }
	.wire.unknown path { stroke-width: 2.5; stroke-dasharray: 9 6; }
	.wire path.glow { stroke: var(--accent); stroke-width: 11; stroke-dasharray: none; opacity: 0.45; }
	.hit { stroke: transparent; stroke-width: 14; }
	text { fill: var(--text); font-size: 12px; pointer-events: none; }
	.name { font-size: 14px; font-weight: 600; }
	.kind { fill: var(--muted); font-size: 11.5px; }
	.middle text { text-anchor: middle; }
	.small .name { font-size: 12px; }
	.small .kind { font-size: 11px; }
	.card, .guest, .fold { cursor: pointer; outline: none; }
	.area { fill: transparent; }
	.card:hover :global(.body) { stroke-width: 2.5; }
	.halo { fill: none; stroke: transparent; stroke-width: 2.5; pointer-events: none; }
	:is(.card.on, .card.marked, .card:focus-visible) > .halo { stroke: var(--accent); }
	.card.marked > .halo { fill: var(--accent); fill-opacity: 0.1; }
	.card:focus-visible > .halo { stroke-width: 3.5; }
	.row { fill: transparent; stroke: none; }
	:is(.guest, .fold):hover > .row, .guest.marked > .row { fill: var(--raised); }
	:is(.guest.on, .guest.marked) > .row { stroke: var(--accent); stroke-width: 2; }
	:is(.guest, .fold):focus-visible > .row { stroke: var(--accent); stroke-width: 3; }
	.mark { color: var(--plan-line); }
	.fold { color: var(--muted); }
	.fold text { fill: var(--muted); font-size: 11.5px; }
	.labels { pointer-events: none; }
	.labels text { font-size: 10.5px; font-weight: 600; text-anchor: middle; }
	.labels .inverse { fill: var(--bg); }
	.far .labels { display: none; }
	.jack { fill: var(--bg); stroke-width: 1.5; }
	.sign { fill: none; stroke: var(--text); stroke-width: 1.4; stroke-linecap: round; stroke-linejoin: round; }
	.mini { position: absolute; right: 12px; bottom: 12px; width: 184px; height: 118px; border: 1px solid var(--line); border-radius: 10px; background: var(--panel); cursor: pointer; touch-action: none; }
	.mini rect { fill: var(--plan-line); fill-opacity: 0.6; }
	.mini .wall { fill: var(--plan-wall); }
	.mini .picked { fill: var(--accent); fill-opacity: 1; }
	.mini .window { fill: var(--accent); fill-opacity: 0.08; stroke: var(--accent); stroke-width: 2; vector-effect: non-scaling-stroke; }
	.handle { opacity: 0; cursor: crosshair; }
	:is(.card, .guest):hover > .handle, :is(.card, .guest).on > .handle, .from > .handle { opacity: 1; }
	.handle circle { fill: var(--accent); }
	.handle .reach { fill: transparent; }
	.handle path { stroke: var(--bg); stroke-width: 1.6; stroke-linecap: round; }
	.band { fill: var(--accent); fill-opacity: 0.12; stroke: var(--accent); stroke-width: 1.5; vector-effect: non-scaling-stroke; pointer-events: none; }
	.pull { fill: none; stroke: var(--accent); stroke-width: 2.5; stroke-dasharray: 6 4; pointer-events: none; }
	.pulling, .pulling * { cursor: crosshair; }
	.pulling :is(.card:not(.from) > .halo, .guest:not(.from) > .row) { stroke: var(--accent); stroke-width: 1; stroke-dasharray: 4 3; }
	.pulling :is(.card.target > .halo, .guest.target > .row) { stroke-width: 3; stroke-dasharray: none; }
</style>
