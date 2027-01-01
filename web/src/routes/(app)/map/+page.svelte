<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { api, ApiError, type GraphData, type Impact, type Relation, type RelationType } from '#lib/api/client.ts';
	import Icon from '#lib/components/Icon.svelte';
	import ImpactList from '#lib/components/ImpactList.svelte';
	import Led from '#lib/components/Led.svelte';
	import MapKinds from '#lib/components/MapKinds.svelte';
	import RelationDialog from '#lib/components/RelationDialog.svelte';
	import Relations from '#lib/components/Relations.svelte';
	import type RelationMapComponent from '#lib/components/RelationMap.svelte';
	import SaveView from '#lib/components/SaveView.svelte';
	import TypeIcon from '#lib/components/TypeIcon.svelte';
	import { download, toPng, toSvg } from '#lib/graph/export.ts';
	import { applyFilter, arrange, relationTypes, type Point } from '#lib/graph/graph.ts';
	import { errorText, relationLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { emptyFilter } from '#lib/views.svelte.ts';
	import { undoRelation } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	const params = $derived(page.url.searchParams);
	const root = $derived(params.get('root') ?? '');
	const depth = $derived(Math.min(6, Math.max(1, Number(params.get('depth')) || 2)));
	const isolated = $derived(params.get('isolated') === 'true');
	const typeId = $derived(params.get('type') ?? '');
	const tag = $derived(params.get('tag') ?? '');
	const impactOf = $derived(params.get('impact') ?? '');

	let RelationMap = $state.raw<typeof RelationMapComponent | null>(null);
	let map = $state<RelationMapComponent>();
	let data = $state.raw<GraphData | null>(null);
	let positions = $state.raw(new Map<string, Point>());
	let error = $state('');
	let busy = $state(true);
	let moved = $state(false);
	let asList = $state(false);
	let noWebgl = $state(false);
	let types = $state.raw<ReadonlySet<RelationType>>(new Set(relationTypes));
	let selected = $state('');
	let relation = $state('');
	let connecting = $state(false);
	let first = $state('');
	let pair = $state.raw<{ source: string; target: string } | null>(null);
	let query = $state('');
	let missed = $state(false);
	let impact = $state.raw<Impact | null>(null);
	let panel = $state(matchMedia('(min-width: 900px)').matches);

	const byId = $derived(new Map(data?.nodes.map((n) => [n.id, n])));
	const shown = $derived(data ? applyFilter(data, { types, typeId, tag }) : null);
	const tags = $derived([...new Set(data?.nodes.flatMap((n) => n.tags))].sort());
	const usedTypes = $derived(workspace.types.filter((t) => t.id === typeId || data?.nodes.some((n) => n.typeId === t.id)));
	const focus = $derived(impact && impactOf ? new Set([impactOf, ...impact.steps.map((s) => s.entry.id)]) : null);
	const everything = $derived(new Set(shown?.nodes.map((n) => n.id)));
	const title = (id: string) => byId.get(id)?.title ?? workspace.byId.get(id)?.title ?? '';
	const current = $derived(byId.get(selected));
	const currentRelation = $derived(data?.relations.find((r) => r.id === relation));

	let request = 0;
	async function load(keep: boolean) {
		const mine = ++request;
		busy = true;
		error = '';
		try {
			RelationMap ??= (await import('#lib/components/RelationMap.svelte')).default;
			const next = await api.graph({ root, depth, isolated });
			const known = new Map(next.nodes.flatMap((n) => (n.x === undefined || n.y === undefined ? [] : [[n.id, { x: n.x, y: n.y }] as const])));
			if (keep) for (const [id, p] of positions) known.set(id, p);
			const placed = await arrange(next, known);
			if (mine !== request) return;
			positions = placed;
			data = next;
			if (!keep) moved = false;
			if (selected && !next.nodes.some((n) => n.id === selected)) selected = '';
			relation = '';
		} catch (e) {
			if (mine === request) error = e instanceof ApiError && e.status === 404 ? m.not_found_text() : errorText(e);
		} finally {
			if (mine === request) busy = false;
		}
	}
	$effect(() => {
		void [root, depth, isolated];
		selected = root;
		untrack(() => void load(false));
	});
	$effect(() => {
		if (workspace.restored) untrack(() => void load(true));
	});
	$effect(() => {
		void workspace.restored;
		const id = impactOf;
		impact = null;
		if (!id) return;
		api.impact(id).then((r) => { if (id === impactOf) impact = r; }, (e) => (workspace.notice = errorText(e)));
	});

	function set(changes: Record<string, string>) {
		const next = new URLSearchParams(params.toString());
		for (const [key, value] of Object.entries(changes)) {
			if (value) next.set(key, value);
			else next.delete(key);
		}
		void goto(`/map?${next}`, { replace: true, reset: false });
	}

	function select(id: string) {
		relation = '';
		if (!connecting || !id) {
			selected = id;
			if (id) panel ||= matchMedia('(min-width: 900px)').matches;
			return;
		}
		if (!first) first = id;
		else if (id !== first) {
			pair = { source: first, target: id };
			stopConnecting();
		}
	}
	function startConnecting() {
		selected = relation = ''; // sonst träten mögliche Ziele zurück
		connecting = true;
	}
	function stopConnecting() {
		connecting = false;
		first = '';
	}

	function find(event: SubmitEvent) {
		event.preventDefault();
		const q = query.trim().toLowerCase();
		const hit = q ? (shown?.nodes.find((n) => n.title.toLowerCase() === q) ?? shown?.nodes.find((n) => n.title.toLowerCase().includes(q))) : undefined;
		missed = !!q && !hit;
		if (hit) {
			selected = hit.id;
			map?.reveal(hit.id);
		}
	}

	async function savePositions(reset = false) {
		try {
			await api.savePositions(root, reset ? [] : [...positions].map(([id, p]) => ({ id, ...p })));
			moved = false;
			if (reset) await load(false);
			else workspace.notice = m.map_saved();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	async function removeRelation(r: Relation) {
		try {
			await api.removeRelation(r.id);
			workspace.offerUndo(m.relation_removed(), [undoRelation(api, r, `${title(r.sourceId)} – ${title(r.targetId)}`)]);
			await load(true);
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	async function save(format: 'svg' | 'png') {
		if (!shown || !map) return;
		try {
			const legend = Object.fromEntries(relationTypes.map((t) => [t, relationLabel(t)])) as Record<RelationType, string>;
			const image = toSvg(shown, positions, map.palette(), legend);
			download(format === 'svg' ? new Blob([image.svg], { type: 'image/svg+xml' }) : await toPng(image), `racklore.${format}`);
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	const message = $derived(
		busy ? `${m.map_layout()} …` : connecting ? (first ? m.map_connect_target({ title: title(first) }) : m.map_connect_source()) : missed ? m.map_no_match() : moved ? m.map_unsaved() : ''
	);
	const toggle = (t: RelationType) => {
		const next = new Set(types);
		if (!next.delete(t)) next.add(t);
		types = next;
	};
</script>

<svelte:head><title>{m.map()} – Racklore</title></svelte:head>
<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && connecting) stopConnecting(); }} />

<div class={['layout', { panel }]}>
	<div class="main">
		<div class="bar">
			<h1>{#if root}{m.map_local()} {title(root)}{:else}{m.map()}{/if}</h1>
			<MapKinds />
			<span class="spacer"></span>
			<form onsubmit={find}><input type="search" bind:value={query} oninput={() => (missed = false)} aria-label={m.map_search()} placeholder={m.map_search()} maxlength="200" /></form>
			{#if root}
				<label class="inline">{m.map_depth()}
					<select value={String(depth)} onchange={(e) => set({ depth: e.currentTarget.value })}>{#each [1, 2, 3, 4, 5, 6] as d (d)}<option value={String(d)}>{d}</option>{/each}</select>
				</label>
				<a class="button" href="/map">{m.map_all()}</a>
			{/if}
			<button aria-pressed={connecting} onclick={() => (connecting ? stopConnecting() : startConnecting())} disabled={asList || noWebgl}>{m.map_connect()}</button>
			{#if !noWebgl}<button onclick={() => (asList = !asList)}>{asList ? m.map_as_graph() : m.map_as_list()}</button>{/if}
			<button class="icon" onclick={() => (panel = !panel)} aria-label={m.map_panel()} aria-expanded={panel} aria-controls="map-panel"><Icon name="panel" /></button>
		</div>
		{#if noWebgl}<p class="hint">{m.map_no_webgl()}</p>{/if}
		{#if error}<div class="note stack"><p class="alert" role="alert">{error}</p><p><button onclick={() => load(false)}>{m.retry()}</button></p></div>{/if}

		<div class="stage">
			{#if shown && !error}
				{#if data!.nodes.length === 0}<p class="note muted">{m.map_empty()}</p>
				{:else if asList || noWebgl}
					<div class="scroll">
						<table>
							<caption class="visually-hidden">{m.relations()}</caption>
							<thead><tr><th scope="col">{m.entry()}</th><th scope="col">{m.relation_kind()}</th><th scope="col">{m.relation_target()}</th><th></th></tr></thead>
							<tbody>
								{#each shown.relations as r (r.id)}
									{const from = $derived(byId.get(r.sourceId)!)}
									{const to = $derived(byId.get(r.targetId)!)}
									<tr>
										<td><a href={nodeHref(from)}>{from.title}</a></td>
										<td>{relationLabel(r.type)}{#if r.note}<small class="muted"> {r.note}</small>{/if}</td>
										<td><a href={nodeHref(to)}>{to.title}</a></td>
										<td>{#if r.canEdit}<button class="icon" onclick={() => removeRelation(r)} aria-label={m.relation_remove({ title: to.title })}><Icon name="close" size={13} /></button>{/if}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
				{:else if RelationMap}
					<RelationMap bind:this={map} data={shown} {positions} selected={connecting ? first : selected} {relation} focus={connecting ? everything : focus} {connecting} onselect={select} onrelation={(id) => { selected = ''; relation = id; panel = true; }} onmoved={() => (moved = true)} onfailed={() => (noWebgl = true)} />
					<div class="zoom">
						<button class="icon" onclick={() => map?.zoom(0.6)} aria-label={m.zoom_in()}><Icon name="plus" /></button>
						<button class="icon" onclick={() => map?.zoom(1.7)} aria-label={m.zoom_out()}><Icon name="minus" /></button>
						<button onclick={() => map?.fit()}>{m.map_fit()}</button>
					</div>
				{/if}
			{/if}
			<!-- Über der Karte, damit sie beim Einblenden nicht verrutscht. -->
			<p class={['message', { empty: !message }]} role="status">{message}</p>
		</div>
		<div class="foot">
			{#if shown}<span class="muted">{m.map_counts({ nodes: shown.nodes.length, relations: shown.relations.length })}</span>{/if}
			{#if data?.hidden}<span class="muted">{m.map_hidden({ count: data.hidden })}</span>{/if}
			<span class="spacer"></span>
			<button onclick={() => savePositions()} disabled={!data?.nodes.length} class={{ primary: moved }}>{m.map_save()}</button>
			<button onclick={() => savePositions(true)} disabled={!data?.nodes.length}>{m.map_rearrange()}</button>
			<button onclick={() => save('svg')} disabled={!shown?.nodes.length || !map}>{m.map_export_svg()}</button>
			<button onclick={() => save('png')} disabled={!shown?.nodes.length || !map}>{m.map_export_png()}</button>
		</div>
	</div>

	<aside id="map-panel" hidden={!panel} aria-label={m.map_panel()}>
		<button class="icon narrow" onclick={() => (panel = false)} aria-label={m.close()}><Icon name="close" /></button>
		{#if impactOf}
			<ImpactList title={m.impact_title({ title: title(impactOf) })} {impact} onclose={() => set({ impact: '' })} />
		{/if}
		{#if current}
			<section>
				<h2 class="named"><TypeIcon name={workspace.icon(current)} tile />{current.title}</h2>
				<p class="facts"><span class="muted">{typeName(workspace.typeById.get(current.typeId)!)}</span><Led status={current.status} label /></p>
				<div class="actions">
					<a class="button" href={nodeHref(current)}>{m.map_open()}</a>
					{#if current.id !== root}<a class="button" href="/map?root={current.id}">{m.map_around()}</a>{/if}
					{#if current.id !== impactOf}<button onclick={() => set({ impact: current.id })}>{m.impact()}</button>{/if}
				</div>
				{#key data}<Relations id={current.id} onchanged={() => load(true)} onselect={(id) => { select(id); map?.reveal(id); }} />{/key}
			</section>
		{:else if currentRelation}
			<section>
				<p class="sentence"><strong>{title(currentRelation.sourceId)}</strong> {relationLabel(currentRelation.type)} <strong>{title(currentRelation.targetId)}</strong></p>
				{#if currentRelation.note}<p class="muted">{currentRelation.note}</p>{/if}
				{#if currentRelation.canEdit}<p><button class="danger" onclick={() => removeRelation(currentRelation)}>{m.delete()}</button></p>{/if}
			</section>
		{/if}
		<section class="stack">
			<fieldset>
				<legend>{m.map_types()}</legend>
				{#each relationTypes as t (t)}
					<label class="check"><input type="checkbox" checked={types.has(t)} onchange={() => toggle(t)} /><svg viewBox="0 0 24 8" width="24" height="8" aria-hidden="true" class={t}><path d="M0 4h{t === 'connected_to' ? 24 : 18}" /><path d="M17 0l7 4-7 4z" class={['tip', { none: t === 'connected_to' }]} /></svg>{relationLabel(t)}</label>
				{/each}
			</fieldset>
			<div>
				<label for="map-type">{m.type()}</label>
				<select id="map-type" value={typeId} onchange={(e) => set({ type: e.currentTarget.value })}><option value="">{m.search_type()}</option>{#each usedTypes as t (t.id)}<option value={t.id}>{typeName(t)}</option>{/each}</select>
			</div>
			<div>
				<label for="map-tag">{m.tags()}</label>
				<select id="map-tag" value={tag} onchange={(e) => set({ tag: e.currentTarget.value })}><option value="">{m.search_tag()}</option>{#if tag && !tags.includes(tag)}<option value={tag}>{tag}</option>{/if}{#each tags as t (t)}<option value={t}>{t}</option>{/each}</select>
			</div>
			{#if !root}<label class="check"><input type="checkbox" checked={isolated} onchange={(e) => set({ isolated: e.currentTarget.checked ? 'true' : '' })} />{m.map_isolated()}</label>{/if}
			<p class="muted small">{m.map_shapes()}</p>
			{#if !root}<SaveView config={{ display: 'map', filter: { ...emptyFilter(), type: typeId, tag }, sort: '', desc: false }} id={params.get('view') ?? ''} />{/if}
		</section>
	</aside>
</div>
{#if pair}<RelationDialog {...pair} onclose={() => (pair = null)} oncreated={() => void load(true)} />{/if}

<style>
	.layout { display: grid; grid-template-columns: minmax(0, 1fr); height: 100%; }
	.layout.panel { grid-template-columns: minmax(0, 1fr) 300px; }
	.main { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
	.bar, .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 14px; }
	.bar { border-bottom: 1px solid var(--line); }
	.foot { border-top: 1px solid var(--line); }
	h1 { font-size: 17px; overflow-wrap: anywhere; }
	.bar form { flex: 1 1 130px; max-width: 230px; }
	.inline { display: flex; align-items: center; gap: 6px; margin: 0; }
	.inline select { width: auto; }
	button[aria-pressed='true'] { border-color: var(--accent); background: var(--raised); }
	.hint { padding: 6px 14px; border-bottom: 1px solid var(--line); background: var(--panel); }
	.stage { position: relative; flex: 1; min-height: 260px; }
	.scroll { position: absolute; inset: 0; overflow: auto; }
	.note { max-width: 60ch; padding: 20px; }
	.zoom { position: absolute; left: 12px; bottom: 12px; display: flex; gap: 4px; }
	.zoom button { background: var(--panel); }
	.message { position: absolute; top: 8px; left: 50%; width: max-content; max-width: calc(100% - 24px); pointer-events: none; padding: 5px 12px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); translate: -50%; }
	.message.empty { display: none; }
	.spacer { flex: 1 0 0; }
	table { width: 100%; border-collapse: collapse; }
	th, td { padding: 4px 14px; border-bottom: 1px solid var(--line); text-align: left; overflow-wrap: anywhere; }
	th { color: var(--muted); font-size: 12.5px; font-weight: 500; }
	aside { min-width: 0; padding: 14px; overflow-y: auto; border-left: 1px solid var(--line); background: var(--panel); }
	aside[hidden] { display: none; }
	aside > :global(section + section) { margin-top: 18px; padding-top: 14px; border-top: 1px solid var(--line); }
	.narrow { display: none; margin-left: auto; }
	aside h2 { overflow-wrap: anywhere; }
	.named { display: flex; align-items: center; gap: 8px; }
	.facts { display: flex; gap: 12px; margin: 4px 0 10px; }
	.sentence { margin-bottom: 8px; overflow-wrap: anywhere; }
	fieldset { margin: 0; padding: 0; border: 0; }
	legend { padding: 0; margin-bottom: 4px; font-weight: 600; }
	.check { display: flex; align-items: center; gap: 8px; min-height: var(--row); margin: 0; color: var(--text); font-size: 14px; }
	.check svg { flex: none; fill: none; stroke: currentColor; stroke-width: 2; }
	.tip { fill: currentColor; stroke: none; }
	.tip.none { display: none; }
	.runs_on { color: var(--rel-runs_on); } .depends_on { color: var(--rel-depends_on); } .reachable_via { color: var(--rel-reachable_via); }
	.connected_to { color: var(--rel-connected_to); } .backs_up_to { color: var(--rel-backs_up_to); } .documented_in { color: var(--rel-documented_in); }
	.small { font-size: 12.5px; }
	@media (width < 900px) {
		.layout.panel { grid-template-columns: minmax(0, 1fr); }
		aside { position: fixed; inset: var(--top) 0 0 auto; z-index: 9; width: min(320px, 90vw); box-shadow: var(--shadow); }
		.narrow { display: flex; }
	}
</style>
