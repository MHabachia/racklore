<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy, tick, untrack } from 'svelte';
	import { api, type Cable, type Impact, type RelationType, type Topology, type TopologyLink } from '#lib/api/client.ts';
	import { media, vlansOf } from '#lib/cable.ts';
	import BulkBar from '#lib/components/BulkBar.svelte';
	import CableDialog from '#lib/components/CableDialog.svelte';
	import CableFacts from '#lib/components/CableFacts.svelte';
	import Cables from '#lib/components/Cables.svelte';
	import ConnectMany from '#lib/components/ConnectMany.svelte';
	import ContextMenu, { type MenuAt, type MenuItem } from '#lib/components/ContextMenu.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import ImpactList from '#lib/components/ImpactList.svelte';
	import Led from '#lib/components/Led.svelte';
	import MapKinds from '#lib/components/MapKinds.svelte';
	import NetPath from '#lib/components/NetPath.svelte';
	import NetPlan from '#lib/components/NetPlan.svelte';
	import NewDevice from '#lib/components/NewDevice.svelte';
	import NodeDialogs from '#lib/components/NodeDialogs.svelte';
	import QuickEdit, { type QuickField } from '#lib/components/QuickEdit.svelte';
	import RelationDialog from '#lib/components/RelationDialog.svelte';
	import TypeIcon from '#lib/components/TypeIcon.svelte';
	import { isMac, showKeys } from '#lib/commands.svelte.ts';
	import { align, snap, Steps, type Layout } from '#lib/graph/arrange.ts';
	import { download, toPng } from '#lib/graph/export.ts';
	import type { Point } from '#lib/graph/graph.ts';
	import { buildPlan, bundleKey, place } from '#lib/graph/plan.ts';
	import { vlanWiring } from '#lib/graph/wiring.ts';
	import { deviceLabel, errorText, mediumLabel, optionLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { combo, typing } from '#lib/shortcuts.ts';
	import { changeLook, undoCable, undoLook, undoRelation } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	const params = $derived(page.url.searchParams);
	const selected = $derived(params.get('entry') ?? '');
	const link = $derived(params.get('cable') ?? '');
	const impactOf = $derived(params.get('impact') ?? '');

	let plan$ = $state<NetPlan>();
	let data = $state.raw<Topology | null>(null);
	let saved = $state.raw(new Map<string, Point>());
	/** Was der Server zuletzt bekommen hat. Weicht saved davon ab, ist noch etwas zu sichern. */
	let written = $state.raw(untrack(() => saved));
	let failed = $state(false);
	let steps = $state.raw(new Steps<Map<string, Point>>());
	let marked = $state.raw<ReadonlySet<string>>(new Set());
	let marking = $state(false);
	let joining = $state.raw<{ ids: string[]; to?: string } | null>(null);
	let adding = $state.raw<Point | null>(null);
	let renaming = $state(false);
	let quick = $state.raw<{ field: QuickField; anchor: HTMLElement } | null>(null);
	let error = $state('');
	let open = $state.raw<ReadonlySet<string>>(new Set());
	let asList = $state(false);
	let panel = $state(matchMedia('(min-width: 900px)').matches);
	let colorBy = $state<'vlan' | 'medium'>('vlan');
	let highlight = $state('');
	let impact = $state.raw<Impact | null>(null);
	let way = $state.raw<string[]>([]);
	let dialog = $state.raw<{ from?: string; to?: string; cable?: Cable } | null>(null);
	let relating = $state.raw<{ source: string; target?: string } | null>(null);
	let menu = $state.raw<MenuAt | null>(null);
	let query = $state('');
	let missed = $state(false);
	let version = $state(0);

	const plan = $derived(data && buildPlan(data.stations, data.links, open));
	const positions = $derived(plan ? place(plan, saved) : new Map<string, Point>());
	const byId = $derived(new Map(data?.stations.map((s) => [s.id, s])));
	const title = (id: string) => byId.get(id)?.title ?? workspace.byId.get(id)?.title ?? '';
	const current = $derived(byId.get(selected));
	const currentType = $derived(workspace.typeById.get(current?.typeId ?? ''));
	const deviceTypes = $derived(currentType?.fields.find((f) => f.key === 'device_type')?.options ?? []);
	const chosen = $derived(data?.stations.filter((s) => marked.has(s.id)) ?? []);
	const bulk = $derived(chosen.filter((s) => s.canEdit).map((s) => ({ ...s, parentId: workspace.byId.get(s.id)?.parentId ?? '' })));
	const currentLink = $derived(data?.links.find((l) => l.id === link));
	const wiring = $derived(vlanWiring(data?.vlans ?? [], data?.links ?? []));
	const cables = $derived(data?.links.filter((l) => !l.relation).length ?? 0);
	const hasGuests = $derived(data?.stations.some((s) => s.hosts.length) ?? false);
	const between = (l: { a: { entryId: string }; b: { entryId: string } }) => m.cable_between({ a: title(l.a.entryId), b: title(l.b.entryId) });

	const focus = $derived.by(() => {
		if (impact) return new Set([impactOf, ...(link && currentLink ? [currentLink.a.entryId, currentLink.b.entryId] : []), ...impact.steps.map((s) => s.entry.id)]);
		if (selected && way.length > 1) return new Set([selected, ...way, ...way.map((id) => plan?.home.get(id) ?? id)]);
		return null;
	});
	const mediumColor = (x: string) => (x ? `var(--wire-${media.indexOf(x as (typeof media)[number]) + 1})` : 'var(--rel-connected_to)');
	function look(l: TopologyLink) {
		const ids = vlansOf(l);
		const base = wiring.look(l);
		const color = colorBy === 'medium' ? mediumColor(l.medium) : base.color;
		const lit = !highlight || ids.includes(Number(highlight));
		return { color: highlight && lit ? 'var(--accent)' : color, width: base.width, dim: !lit };
	}

	let request = 0;
	async function load(keep: boolean) {
		const mine = ++request;
		error = '';
		try {
			const next = await api.topology();
			if (mine !== request) return;
			if (!keep || !data) {
				saved = new Map(next.stations.flatMap((s) => (s.x === undefined || s.y === undefined ? [] : [[s.id, { x: s.x, y: s.y }] as const])));
				written = saved;
			}
			data = next;
			version++;
		} catch (e) {
			if (mine === request) error = errorText(e);
		}
	}
	$effect(() => {
		void workspace.restored;
		untrack(() => void load(true));
	});
	$effect(() => {
		void version;
		const [entry, cable] = [impactOf, link];
		impact = null;
		if (!entry && (!cable || currentLink?.relation !== false)) return;
		(entry ? api.impact(entry) : api.cableImpact(cable)).then(
			(r) => { if (entry === impactOf && cable === link) impact = r; },
			(e) => (workspace.notice = errorText(e))
		);
	});
	$effect(() => {
		void selected;
		way = [];
	});

	function set(changes: Record<string, string>) {
		const next = new URLSearchParams(params.toString());
		for (const [key, value] of Object.entries(changes)) {
			if (value) next.set(key, value);
			else next.delete(key);
		}
		void goto(`/map/plan${next.size ? `?${next}` : ''}`, { replace: true, reset: false });
	}
	const showPanel = () => (panel ||= matchMedia('(min-width: 900px)').matches);
	function select(id: string) {
		marked = new Set();
		if (id) showPanel();
		set({ entry: id, cable: '', impact: '' });
	}
	function selectLink(id: string) {
		marked = new Set();
		panel = true;
		set({ cable: id, entry: '', impact: '' });
	}
	function go(id: string) {
		select(id);
		plan$?.reveal(id);
	}
	function toggle(id: string) {
		const next = new Set(open);
		if (!next.delete(id)) next.add(id);
		open = next;
	}
	const allOpen = $derived(!!plan && plan.cards.every((c) => !c.folded));
	function toggleAll() {
		const bundles = [...open].filter((key) => key === bundleKey(key.slice(bundleKey('').length)));
		open = new Set([...bundles, ...(allOpen ? [] : plan!.cards.filter((c) => c.folded || open.has(c.station.id)).map((c) => c.station.id))]);
	}
	function find(event: SubmitEvent) {
		event.preventDefault();
		const q = query.trim().toLowerCase();
		const hit = q ? (data?.stations.find((s) => s.title.toLowerCase() === q) ?? data?.stations.find((s) => s.title.toLowerCase().includes(q))) : undefined;
		missed = !!q && !hit;
		if (!hit) return;
		const host = plan!.bundled.get(hit.id);
		const home = host ? bundleKey(host) : plan!.home.get(hit.id)!;
		if (home !== hit.id && !open.has(home)) toggle(home);
		go(hit.id);
	}

	// Die Anordnung sichert sich selbst. Immer nur ein Aufruf zur Zeit, damit kein älterer Stand den neueren überschreibt.
	let timer: ReturnType<typeof setTimeout> | undefined;
	let storing = false;
	async function store() {
		clearTimeout(timer);
		if (storing) return;
		storing = true;
		try {
			while (written !== saved) {
				const now = saved;
				await api.savePositions('topology', [...now].map(([id, p]) => ({ id, ...p })));
				written = now;
			}
			failed = false;
		} catch (e) {
			failed = true;
			workspace.notice = errorText(e);
		} finally {
			storing = false;
		}
	}
	function queue() {
		clearTimeout(timer);
		timer = setTimeout(() => void store(), 500);
	}
	onDestroy(() => {
		if (saved !== written) void store();
	});

	let before: Map<string, Point> | null = null;
	/** Ab der ersten Bewegung steht alles fest, sonst rückte beim Verschieben einer Karte der Rest nach. */
	function moveTo(to: ReadonlyMap<string, Point>) {
		before ??= saved;
		saved = new Map([...saved, ...positions, ...to]);
	}
	function settle() {
		if (!before) return;
		steps = steps.push(before);
		before = null;
		queue();
	}
	function arrange(to: ReadonlyMap<string, Point>) {
		if (!to.size) return;
		moveTo(to);
		settle();
	}
	function step(to: ReturnType<typeof steps.undo>) {
		if (!to || before) return;
		saved = to.value;
		steps = to.steps;
		queue();
	}
	const back = () => step(steps.undo(saved));
	const forth = () => step(steps.redo(saved));
	async function rearrange() {
		if (saved.size) {
			before = saved;
			saved = new Map();
			settle();
		}
		await tick();
		plan$?.fit();
	}

	const layouts: [Layout, () => string][] = [['row', m.plan_align_row], ['column', m.plan_align_column], ['spread-x', m.plan_spread_x], ['spread-y', m.plan_spread_y]];
	const movers = $derived(new Set(chosen.map((s) => plan!.home.get(s.id)!)));
	function mark(ids: readonly string[], how: 'toggle' | 'add' | 'set') {
		const next = new Set(how === 'set' ? [] : marked);
		// Wer schon ein Gerät gewählt hat und weitere dazunimmt, meint das erste mit.
		if (how !== 'set' && !next.size && current) next.add(current.id);
		for (const id of ids) if (how !== 'toggle' || !next.delete(id)) next.add(id);
		marked = next;
		if (next.size) showPanel();
		if (next.size && (selected || link || impactOf)) set({ entry: '', cable: '', impact: '' });
	}
	const markAll = () => mark(plan!.cards.map((c) => c.station.id), 'set');
	function keys(e: KeyboardEvent) {
		if (!plan || asList || typing(e.target)) return;
		const pressed = combo(e, isMac);
		const act = pressed === 'mod+z' ? (e.shiftKey ? forth : back) : pressed === 'mod+y' ? forth : pressed === 'mod+a' ? markAll : null;
		if (!act) return;
		e.preventDefault();
		act();
	}

	const canCreate = $derived(workspace.canEditRoot || workspace.nodes.some((n) => n.kind === 'folder' && n.canEdit));
	async function created(id: string) {
		if (adding) arrange(new Map([[id, snap(adding)]]));
		await load(true);
		if (byId.has(id)) select(id);
		else workspace.notice = m.plan_new_hidden();
	}
	function fieldsOf(typeId: string): [QuickField, () => string][] {
		const addresses = workspace.typeById.get(typeId)?.fields.some((f) => f.kind === 'interfaces');
		return [['status', m.status], ...(addresses ? [['addresses', m.column_addresses] as [QuickField, () => string]] : []), ['tags', m.tags], ['icon', m.type_icon]];
	}
	async function redevice(s: { id: string; title: string }, to: string) {
		try {
			const from = await changeLook(api, workspace.typeById, s.id, 'device_type', to);
			if (from !== to) workspace.offerUndo(m.plan_device_changed({ title: s.title }), [undoLook(api, workspace.typeById, s, 'device_type', from, to)]);
			await Promise.all([workspace.refreshTree(), load(true)]);
		} catch (e) {
			workspace.notice = errorText(e);
			await load(true);
		}
	}
	async function remove(l: TopologyLink) {
		try {
			if (l.relation) {
				await api.removeRelation(l.id);
				const was = { id: l.id, sourceId: l.a.entryId, targetId: l.b.entryId, type: 'connected_to', note: l.note, auto: false, canEdit: true } as const;
				workspace.offerUndo(m.relation_removed(), [undoRelation(api, was, between(l))]);
			} else {
				await api.removeCable(l.id);
				workspace.offerUndo(m.cable_removed(), [undoCable(api, l, between(l))]);
			}
			if (link === l.id) set({ cable: '' });
			await load(true);
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	const canAdd = $derived(workspace.nodes.some((n) => n.kind === 'entry' && n.canEdit));
	const editLink = (l: TopologyLink) => (dialog = l.relation ? { from: l.a.entryId, to: l.b.entryId } : { from: l.a.entryId, cable: l });
	function connect(from: string, to: string, at: Point) {
		if (marked.has(from) && chosen.length > 1) {
			joining = { ids: chosen.map((s) => s.id), to };
			return;
		}
		menu = {
			at, title: m.cable_between({ a: title(from), b: title(to) }), items: [
				{ label: m.plan_as_cable(), icon: 'cable', run: () => (dialog = { from, to }) },
				{ label: m.plan_as_relation(), icon: 'swap', run: () => (relating = { source: from, target: to }) }
			]
		};
	}
	function openMenu(on: { station: string; link: string }, at: Point) {
		const station = byId.get(on.station);
		const wire = data?.links.find((l) => l.id === on.link);
		const items: MenuItem[] = [];
		if (station && marked.has(station.id) && chosen.length > 1) {
			if (bulk.length) items.push({ label: m.plan_connect_all(), icon: 'cable', run: () => (joining = { ids: chosen.map((s) => s.id) }) });
			for (const [how, label] of layouts) items.push({ label: label(), icon: how === 'row' || how === 'spread-x' ? 'swap' : 'menu', run: () => arrange(align(how, plan!, positions, movers)) });
			items.push({ label: m.select_none(), icon: 'close', run: () => (marked = new Set()) });
			menu = { at, title: m.selected({ count: chosen.length }), items };
			return;
		}
		if (station) {
			items.push({ label: m.map_open(), icon: 'eye', href: nodeHref(station) });
			if (station.canEdit)
				items.push(
					{ label: m.plan_cable_from(), icon: 'cable', run: () => (dialog = { from: station.id }) },
					{ label: m.plan_relation_from(), icon: 'swap', run: () => (relating = { source: station.id }) }
				);
			items.push({ label: m.impact(), icon: 'power', run: () => { showPanel(); set({ entry: station.id, cable: '', impact: station.id }); } });
		} else if (wire) {
			items.push({ label: m.plan_details(), icon: 'panel', run: () => selectLink(wire.id) });
			if (wire.canEdit)
				items.push(
					{ label: wire.relation ? m.cable_from_relation() : m.edit(), icon: wire.relation ? 'cable' : 'pen', run: () => editLink(wire) },
					{ label: m.delete(), icon: 'trash', danger: true, run: () => void remove(wire) }
				);
		} else {
			const here = plan$!.spot(at);
			if (canCreate) items.push({ label: m.plan_new_here(), icon: 'plus', run: () => (adding = here) });
			if (canAdd) items.push({ label: m.cable_add(), icon: 'cable', run: () => (dialog = {}) });
			items.push({ label: m.plan_select_all(), icon: 'check', run: markAll }, { label: m.map_fit(), icon: 'search', run: () => plan$?.fit() }, { label: m.map_rearrange(), icon: 'path', run: () => void rearrange() });
		}
		menu = { at, title: station?.title ?? (wire ? between(wire) : m.plan()), items };
	}
	function related(type: RelationType) {
		if (type !== 'connected_to' && type !== 'runs_on') workspace.notice = m.plan_relation_elsewhere();
		void load(true);
	}
	async function save(format: 'svg' | 'png') {
		try {
			const image = plan$!.toSvg();
			download(format === 'svg' ? new Blob([image.svg], { type: 'image/svg+xml' }) : await toPng(image), `racklore-${m.plan().toLowerCase()}.${format}`);
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	const message = $derived(missed ? m.map_no_match() : failed ? m.map_unsaved() : '');
	const legend = $derived(
		colorBy === 'medium'
			? media.filter((x) => data?.links.some((l) => l.medium === x)).map((x) => ({ color: mediumColor(x), text: mediumLabel(x), wide: false }))
			: wiring.legend
	);
</script>

<svelte:head><title>{m.plan()} – Racklore</title></svelte:head>

<svelte:window onkeydown={keys} onpagehide={() => { if (saved !== written) void store(); }} />
<div class={['layout', { panel }]}>
	<div class="main">
		<div class="bar">
			<h1>{m.map()}</h1>
			<MapKinds />
			<span class="spacer"></span>
			<form onsubmit={find}><input type="search" bind:value={query} oninput={() => (missed = false)} aria-label={m.map_search()} placeholder={m.map_search()} maxlength="200" /></form>
			{#if canAdd}<button onclick={() => (dialog = { from: selected })}><Icon name="plus" />{m.cable_add()}</button>{/if}
			<button onclick={() => (asList = !asList)}>{asList ? m.map_as_graph() : m.map_as_list()}</button>
			<button class="icon" onclick={() => (panel = !panel)} aria-label={m.map_panel()} aria-expanded={panel} aria-controls="map-panel"><Icon name="panel" /></button>
		</div>
		{#if error}<div class="note stack"><p class="alert" role="alert">{error}</p><p><button onclick={() => load(false)}>{m.retry()}</button></p></div>{/if}
		{#if data?.stations.length && !data.stations.some((s) => s.role === 'internet')}<p class="hint">{m.plan_no_internet()}</p>{/if}

		<div class="stage">
			{#if error}{:else if !plan || !data}<p class="note muted" role="status">{m.loading()} …</p>
			{:else if !data.stations.length}<p class="note muted">{m.plan_empty()}</p>
			{:else if asList}
				<div class="scroll">
					<table>
						<caption class="visually-hidden">{m.cables()}</caption>
						<thead><tr><th scope="col">{m.cable_from()}</th><th scope="col">{m.cable_to()}</th><th scope="col">{m.cable_vlan_details()}</th><th></th></tr></thead>
						<tbody>
							{#each data.links as l (l.id)}
								<tr>
									{#each [l.a, l.b] as end, i (i)}
										<td><a href={nodeHref(byId.get(end.entryId)!)}>{title(end.entryId)}</a> <small class="muted">{end.port ? m.cable_port({ port: end.port }) : m.cable_port_unknown()}</small></td>
									{/each}
									<td>{#if l.relation}<span class="muted">{m.plan_relation_only()}</span>{:else}<CableFacts cable={l} />{/if}</td>
									<td>{#if l.canEdit}<button class="icon" onclick={() => editLink(l)} aria-label={l.relation ? `${m.cable_from_relation()}: ${between(l)}` : `${m.cable_edit()}: ${between(l)}`}><Icon name={l.relation ? 'plus' : 'pen'} /></button>{/if}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{:else}
				<NetPlan bind:this={plan$} {plan} {positions} {look} {selected} {link} {focus} {open} onselect={select} onlink={selectLink} ontoggle={toggle} onconnect={connect} onmenu={openMenu}
					{marked} {marking} onmark={mark} onmove={moveTo} onsettle={settle} />
				<div class="zoom">
					<button class="icon" onclick={() => plan$?.zoom(1.5)} aria-label={m.zoom_in()}><Icon name="plus" /></button>
					<button class="icon" onclick={() => plan$?.zoom(0.67)} aria-label={m.zoom_out()}><Icon name="minus" /></button>
					<button onclick={() => plan$?.fit()}>{m.map_fit()}</button>
					<button onclick={() => (marking = !marking)} aria-pressed={marking}>{m.plan_select()}</button>
				</div>
				{#if chosen.length && !panel}<button class="primary count" onclick={() => (panel = true)}>{m.selected({ count: chosen.length })}</button>{/if}
			{/if}
			<p class={['message', { empty: !message }]} role="status">{message}</p>
		</div>
		<div class="foot">
			{#if data}<span class="muted">{m.plan_counts({ devices: data.stations.length, cables })}</span>{#if data.links.length > cables}<span class="muted">{m.plan_guesses({ count: data.links.length - cables })}</span>{/if}{/if}
			<span class="spacer"></span>
			<span class="muted" role="status">{!failed && steps.touched && saved === written ? m.map_saved() : ''}</span>
			{#if failed}<button class="primary" onclick={store}>{m.map_save()}</button>{/if}
			<button class="icon" onclick={back} disabled={!steps.past.length} aria-label={m.plan_undo()} title="{m.plan_undo()} ({showKeys('mod+z')})"><Icon name="undo" /></button>
			<button class="icon" onclick={forth} disabled={!steps.future.length} aria-label={m.plan_redo()} title={m.plan_redo()}><Icon name="redo" /></button>
			<button onclick={rearrange} disabled={!saved.size}>{m.map_rearrange()}</button>
			<button onclick={() => save('svg')} disabled={!data?.stations.length || asList}>{m.map_export_svg()}</button>
			<button onclick={() => save('png')} disabled={!data?.stations.length || asList}>{m.map_export_png()}</button>
		</div>
	</div>

	<aside id="map-panel" hidden={!panel} aria-label={m.map_panel()}>
		<button class="icon narrow" onclick={() => (panel = false)} aria-label={m.close()}><Icon name="close" /></button>
		{#if chosen.length && !asList}
			<section class="picked">
				{#if bulk.length}<BulkBar items={bulk} bind:selected={marked} onchanged={() => load(true)} />
				{:else}<p class="muted" role="status">{m.selected({ count: chosen.length })}</p>{/if}
				{#if chosen.length > 1}
					<div class="actions" role="group" aria-label={m.plan_align()}>
						{#if bulk.length}<button onclick={() => (joining = { ids: chosen.map((s) => s.id) })}><Icon name="cable" />{m.plan_connect_all()}</button>{/if}
						{#each layouts as [how, label] (how)}<button onclick={() => arrange(align(how, plan!, positions, movers))} disabled={movers.size < 2}>{label()}</button>{/each}
					</div>
				{/if}
			</section>
		{/if}
		{#if currentLink}
			<section class="stack">
				<h2>{m.cable_title({ names: between(currentLink) })}</h2>
				{#if currentLink.relation}<p class="muted">{m.cable_relation_text()}</p>
				{:else}
					<ul class="ends">{#each [currentLink.a, currentLink.b] as end, i (i)}<li><button class="target" onclick={() => go(end.entryId)}>{title(end.entryId)}</button> <span class="muted">{end.port ? m.cable_port({ port: end.port }) : m.cable_port_unknown()}</span></li>{/each}</ul>
					<CableFacts cable={currentLink} />
				{/if}
				{#if currentLink.canEdit}
					<div class="actions">
						<button class={{ primary: currentLink.relation }} onclick={() => editLink(currentLink)}>{currentLink.relation ? m.cable_from_relation() : m.edit()}</button>
						<button class="danger" onclick={() => remove(currentLink)}>{m.delete()}</button>
					</div>
				{/if}
			</section>
		{/if}
		{#if impactOf || (currentLink && !currentLink.relation)}
			<ImpactList title={impactOf ? m.impact_title({ title: title(impactOf) }) : m.impact_cable({ names: between(currentLink!) })} {impact} onclose={() => set(impactOf ? { impact: '' } : { cable: '' })} />
		{/if}
		{#if current}
			<section>
				<h2 class="named"><TypeIcon name={workspace.icon(current)} tile />{current.title}</h2>
				<p class="facts"><span class="muted">{current.deviceType ? deviceLabel(current.deviceType) : typeName(workspace.typeById.get(current.typeId)!)}</span><Led status={current.status} label /></p>
				<div class="actions">
					<a class="button" href={nodeHref(current)}>{m.map_open()}</a>
					{#if current.id !== impactOf}<button onclick={() => set({ impact: current.id })}>{m.impact()}</button>{/if}
				</div>
				{#if current.canEdit}
					<div class="actions edits" role="group" aria-label={m.plan_edit({ title: current.title })}>
						<button onclick={() => (renaming = true)}>{m.rename()}</button>
						{#each fieldsOf(current.typeId) as [field, label] (field)}<button onclick={(e) => (quick = { field, anchor: e.currentTarget })}>{label()}</button>{/each}
					</div>
					{#if deviceTypes.length}
						<div class="device">
							<label for="plan-device">{m.field_device_type()}</label>
							<select id="plan-device" value={current.deviceType} onchange={(e) => redevice(current, e.currentTarget.value)}><option value="">–</option>{#each deviceTypes as o (o)}<option value={o}>{optionLabel(currentType!, o)}</option>{/each}</select>
						</div>
					{/if}
				{/if}
				{#if current.hidden}<p class="muted small">{m.plan_hidden()}</p>{/if}
				<NetPath id={current.id} {version} onloaded={(ids) => (way = ids)} />
				{#key version}<Cables id={current.id} onchanged={() => load(true)} onselect={go} />{/key}
			</section>
		{/if}
		<section class="stack">
			<div>
				<label for="plan-color">{m.plan_color()}</label>
				<select id="plan-color" bind:value={colorBy}><option value="vlan">{m.plan_color_vlan()}</option><option value="medium">{m.plan_color_medium()}</option></select>
			</div>
			{#if wiring.used.length}
				<div>
					<label for="plan-vlan">{m.plan_highlight()}</label>
					<select id="plan-vlan" bind:value={highlight}><option value="">{m.plan_highlight_none()}</option>{#each wiring.used as v (v)}<option value={String(v)}>{wiring.name(v)}</option>{/each}</select>
				</div>
			{/if}
			{#if hasGuests}<label class="check"><input type="checkbox" checked={allOpen} onchange={toggleAll} />{m.plan_guests_open()}</label>{/if}
			<ul class="legend">
				{#each legend as x (x.text)}<li><svg viewBox="0 0 26 8" width="26" height="8" aria-hidden="true"><path d="M0 4h26" style:stroke={x.color} stroke-width={x.wide ? 4 : 2.5} /></svg>{x.text}</li>{/each}
				<li><svg viewBox="0 0 26 8" width="26" height="8" aria-hidden="true"><path d="M0 4h26" style:stroke="var(--rel-connected_to)" stroke-width="2.5" /></svg>{colorBy === 'vlan' ? m.cable_vlan_none() : m.plan_medium_unknown()}</li>
				<li><svg viewBox="0 0 26 8" width="26" height="8" aria-hidden="true"><path d="M0 4h26" style:stroke="var(--rel-connected_to)" stroke-width="2.5" stroke-dasharray="7 4" /></svg>{m.plan_dashed()}</li>
			</ul>
			<p><a href="/boot-order">{m.boot()}</a></p>
		</section>
	</aside>
</div>
{#if menu}{#key menu}<ContextMenu {...menu} onclose={() => (menu = null)} />{/key}{/if}
{#if joining}<ConnectMany {...joining} links={data?.links ?? []} onclose={() => (joining = null)} onchanged={() => load(true)} />{/if}
{#if adding}<NewDevice onclose={() => (adding = null)} oncreated={created} />{/if}
{#if renaming && current && workspace.byId.get(current.id)}<NodeDialogs action={{ kind: 'rename', node: workspace.byId.get(current.id)! }} onclose={() => (renaming = false)} onchanged={() => void load(true)} />{/if}
{#if quick && current}{#key quick}<QuickEdit id={current.id} title={current.title} status={current.status} {...quick} onclose={() => (quick = null)} onsaved={() => load(true)} />{/key}{/if}
{#if relating}<RelationDialog {...relating} onclose={() => (relating = null)} oncreated={related} />{/if}
{#if dialog}<CableDialog {...dialog} onclose={() => (dialog = null)} onchanged={() => { if (currentLink?.relation) set({ cable: '' }); return load(true); }} />{/if}

<style>
	.layout { display: grid; grid-template-columns: minmax(0, 1fr); height: 100%; }
	.layout.panel { grid-template-columns: minmax(0, 1fr) 320px; }
	.main { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
	.bar, .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 14px; }
	.bar { border-bottom: 1px solid var(--line); }
	.foot { border-top: 1px solid var(--line); }
	h1 { font-size: 17px; }
	.bar form { flex: 1 1 130px; max-width: 230px; }
	.hint { padding: 8px 14px; border-bottom: 1px solid var(--line); background: var(--panel); }
	.stage { position: relative; flex: 1; min-height: 260px; overflow: hidden; }
	.scroll { position: absolute; inset: 0; overflow: auto; }
	.note { max-width: 60ch; padding: 20px; }
	.zoom { position: absolute; left: 12px; bottom: 12px; display: flex; gap: 4px; }
	.zoom button { background: var(--panel); }
	.count { position: absolute; top: 12px; right: 12px; }
	.message { position: absolute; top: 8px; left: 50%; width: max-content; max-width: calc(100% - 24px); pointer-events: none; padding: 5px 12px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); translate: -50%; }
	.message.empty { display: none; }
	.picked { display: grid; gap: 10px; }
	.picked > :global(.bar) { position: static; margin: 0; box-shadow: none; }
	.edits, .device { margin-top: 8px; }
	.spacer { flex: 1 0 0; }
	table { width: 100%; border-collapse: collapse; }
	th, td { padding: 6px 14px; border-bottom: 1px solid var(--line); text-align: left; overflow-wrap: anywhere; }
	th { color: var(--muted); font-size: 12.5px; font-weight: 500; }
	aside { min-width: 0; padding: 14px; overflow-y: auto; border-left: 1px solid var(--line); background: var(--panel); }
	aside[hidden] { display: none; }
	aside > :global(section + section) { margin-top: 18px; padding-top: 14px; border-top: 1px solid var(--line); }
	.narrow { display: none; margin-left: auto; }
	aside h2 { overflow-wrap: anywhere; }
	.named { display: flex; align-items: center; gap: 8px; }
	.facts { display: flex; gap: 12px; margin: 4px 0 10px; }
	.small { margin-top: 8px; font-size: 12.5px; }
	.ends li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 10px; }
	.target { min-height: 28px; padding: 0; border: 0; background: none; white-space: normal; text-align: left; text-decoration: underline; }
	.check { display: flex; align-items: center; gap: 8px; min-height: var(--row); margin: 0; color: var(--text); font-size: 14px; }
	.legend li { display: flex; align-items: center; gap: 10px; min-height: 24px; font-size: 13px; overflow-wrap: anywhere; }
	.legend svg { flex: none; }
	@media (width < 900px) {
		.layout.panel { grid-template-columns: minmax(0, 1fr); }
		aside { position: fixed; inset: var(--top) 0 0 auto; z-index: 9; width: min(330px, 92vw); box-shadow: var(--shadow); }
		.narrow { display: flex; }
	}
</style>
