<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type Display, type ViewConfig, type ViewFilter } from '#lib/api/client.ts';
	import Icon from '#lib/components/Icon.svelte';
	import Menu from '#lib/components/Menu.svelte';
	import SaveView from '#lib/components/SaveView.svelte';
	import ViewContent from '#lib/components/ViewContent.svelte';
	import { displayLabel, errorText, fieldLabel, optionLabel, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { folderOptions } from '#lib/tree.ts';
	import { configFrom, displays, emptyFilter, filterKeys, viewHref } from '#lib/views.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	const config = $derived(configFrom(page.url.searchParams));
	const view = $derived(page.url.searchParams.get('view') ?? '');
	const folders = $derived(folderOptions(workspace.children, '', true));
	const type = $derived(workspace.typeById.get(config.filter.type));
	const fields = $derived(type?.fields.filter((f) => f.kind !== 'interfaces' && f.kind !== 'ports') ?? []);
	const picked = $derived(fields.find((f) => f.key === config.filter.field));
	// Racks und Netze sind nach dem Namen filterbar, die übrigen Filter gelten Einträgen.
	const full = $derived(config.display !== 'rack' && config.display !== 'network');
	const sortable = $derived(['tree', 'timeline', 'board', 'rack', 'network'].every((d) => d !== config.display));

	const sorts = $derived<[string, string][]>([
		['title', m.title()], ['type', m.type()], ['status', m.status()], ['updated', m.column_updated()], ['interfaces', m.column_addresses()],
		...fields.map((f): [string, string] => [f.key, fieldLabel(type!, f)])
	]);
	/** Aktive Filter als Marken. Der Suchtext steht schon im Feld daneben. */
	const chips = $derived.by(() => {
		const f = config.filter;
		const field = fields.find((x) => x.key === f.field);
		return [
			f.type && { label: `${m.type()}: ${type ? typeName(type) : f.type}`, clear: { type: '', field: '', value: '' } },
			f.status && { label: `${m.status()}: ${statusLabel(f.status)}`, clear: { status: '' } },
			f.tag && { label: `${m.tags()}: ${f.tag}`, clear: { tag: '' } },
			f.folder && { label: `${m.folder()}: ${workspace.byId.get(f.folder)?.title ?? m.no_access()}`, clear: { folder: '' } },
			field && f.value && { label: `${fieldLabel(type!, field)}: ${field.kind === 'select' ? optionLabel(type!, f.value) : f.value}`, clear: { field: '', value: '' } }
		].filter((c) => !!c);
	});

	const uid = $props.id();
	let tags = $state.raw<string[]>([]);
	onMount(async () => {
		try {
			tags = await api.tags();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	});

	function show(next: ViewConfig) {
		void goto(viewHref(next, view), { replace: true, reset: false });
	}
	function filter(changes: Partial<ViewFilter>) {
		clearTimeout(timer);
		// Die gewählten Spalten gehören zum Typ.
		show({ ...config, columns: 'type' in changes ? [] : config.columns, filter: { ...config.filter, ...changes } });
	}
	let timer: ReturnType<typeof setTimeout>;
	function typed(key: 'text' | 'value', value: string) {
		clearTimeout(timer);
		timer = setTimeout(() => filter({ [key]: value.trim() }), 200);
	}
	const sort = (by: string) => show({ ...config, sort: by, desc: config.sort === by && !config.desc });
	// Ein Wechsel der Darstellung soll sich zurückblättern lassen.
	const display = (d: Display) => void goto(viewHref({ ...config, display: d }, view), { reset: false });
</script>

<svelte:head><title>{m.views()} – Racklore</title></svelte:head>

{#snippet choice(key: keyof ViewFilter, label: string, any: string, options: string[][], pick = (value: string) => filter({ [key]: value }))}
	<li class="choice"><label for="{uid}-{key}">{label}</label>
		<select id="{uid}-{key}" value={config.filter[key]} onchange={(e) => pick(e.currentTarget.value)}>
			<option value="">{any}</option>
			{#each options as [value, text] (value)}<option {value}>{text}</option>{/each}
		</select></li>
{/snippet}

<div class="page">
	<div class="head">
		<h1>{m.views()}</h1>
		<SaveView {config} id={view} />
	</div>
	<div class="displays" role="group" aria-label={m.display()}>
		{#each displays as d (d)}<button aria-pressed={config.display === d} onclick={() => display(d)}>{displayLabel(d)}</button>{/each}
	</div>
	<div class="filters">
		<input type="search" value={config.filter.text} oninput={(e) => typed('text', e.currentTarget.value)} aria-label={m.filter_text()} placeholder={m.filter_text()} maxlength="200" />
		{#each chips as c (c.label)}
			<span class="chip">{c.label}<button class="icon" onclick={() => filter(c.clear)} aria-label={m.filter_remove({ label: c.label })}><Icon name="close" size={11} /></button></span>
		{/each}
		{#if full}
			<Menu align="start">
				{#snippet trigger()}<Icon name="filter" />{m.filters()}{/snippet}
				{#snippet children()}
					{@render choice('type', m.type(), m.search_type(), workspace.types.map((t) => [t.id, typeName(t)]), (v) => show({ ...config, sort: 'title', desc: false, columns: [], filter: { ...config.filter, type: v, field: '', value: '' } }))}
					{@render choice('status', m.status(), m.search_status(), ['planned', 'active', 'maintenance', 'offline', 'retired'].map((s) => [s, statusLabel(s)]))}
					{@render choice('tag', m.tags(), m.search_tag(), [...new Set([...(config.filter.tag ? [config.filter.tag] : []), ...tags])].map((t) => [t, t]))}
					{@render choice('folder', m.folder(), m.search_folder(), folders.map((f) => [f.id, '\u2003'.repeat(f.level) + f.title]))}
					{#if fields.length}
						{@render choice('field', m.filter_field(), '–', fields.map((f) => [f.key, fieldLabel(type!, f)]), (v) => filter({ field: v, value: '' }))}
						{#if picked?.kind === 'select'}{@render choice('value', fieldLabel(type!, picked), '–', picked.options.map((o) => [o, optionLabel(type!, o)]))}
						{:else if config.filter.field}<li class="choice"><label for="{uid}-value">{m.filter_value()}</label><input id="{uid}-value" type="search" value={config.filter.value} oninput={(e) => typed('value', e.currentTarget.value)} maxlength="200" /></li>{/if}
					{/if}
				{/snippet}
			</Menu>
			{#if sortable}
				<Menu align="start">
					{#snippet trigger()}<Icon name={config.desc ? 'down' : 'up'} />{sorts.find(([k]) => k === config.sort)?.[1] ?? m.title()}{/snippet}
					{#snippet children()}
						<li class="choice"><label for="{uid}-sort">{m.sort_by()}</label><select id="{uid}-sort" value={config.sort} onchange={(e) => show({ ...config, sort: e.currentTarget.value })}>{#each sorts as [k, label] (k)}<option value={k}>{label}</option>{/each}</select></li>
						<li class="choice"><label for="{uid}-order">{m.sort_order()}</label><select id="{uid}-order" value={String(config.desc)} onchange={(e) => show({ ...config, desc: e.currentTarget.value === 'true' })}><option value="false">{m.sort_asc()}</option><option value="true">{m.sort_desc()}</option></select></li>
					{/snippet}
				</Menu>
			{/if}
		{/if}
		{#if filterKeys.some((k) => config.filter[k])}<button class="quiet" onclick={() => show({ ...config, columns: config.filter.type ? [] : config.columns, filter: emptyFilter() })}>{m.filter_reset()}</button>{/if}
	</div>
	<ViewContent {config} onsort={sort} oncolumns={(columns) => show({ ...config, columns })} />
</div>

<style>
	.page { padding: 22px 32px 40px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
	.displays { display: flex; flex-wrap: wrap; margin: 14px 0 10px; border-bottom: 1px solid var(--line); }
	.displays button { border: 0; border-radius: 0; background: none; color: var(--muted); }
	.displays button[aria-pressed='true'] { color: var(--text); box-shadow: inset 0 -2px var(--accent); }
	.filters { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-bottom: 16px; }
	.filters > input { width: 260px; }
	.chip { display: inline-flex; align-items: center; min-height: 32px; padding-left: 11px; border-radius: var(--radius); background: var(--raised); font-size: 13px; }
	.chip button { width: 30px; min-height: 32px; }
	.choice { padding: 5px 8px; }
	@media (width < 720px) { .page { padding-inline: 14px; } }
</style>
