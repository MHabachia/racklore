<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type AcceptChoice, type AcceptResult, type Finds, type Proposal } from '#lib/api/client.ts';
	import FindDialog from '#lib/components/FindDialog.svelte';
	import FindIssues from '#lib/components/FindIssues.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import NotFound from '#lib/components/NotFound.svelte';
	import TypeIcon from '#lib/components/TypeIcon.svelte';
	import { describeFound, matches } from '#lib/finds.ts';
	import { formatRelative } from '#lib/format.ts';
	import { pickIcon } from '#lib/icons.ts';
	import { errorText, foundReason, optionLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	const STEP = 200;
	let data = $state.raw<Finds | null>(null);
	let error = $state('');
	let query = $state('');
	let hidden = $state(false);
	let limit = $state(STEP);
	let selected = $state.raw<ReadonlySet<string>>(new Set());
	let accepting = $state.raw<Proposal[] | null>(null);

	async function load() {
		try {
			[data] = await Promise.all([api.finds(), workspace.refreshFinds()]);
			const known = new Set(data.proposals.map((p) => p.key));
			selected = new Set([...selected].filter((k) => known.has(k)));
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(() => void (workspace.user?.admin && load()));

	const ignored = $derived(data?.proposals.filter((p) => p.ignored).length ?? 0);
	const list = $derived(data?.proposals.filter((p) => p.ignored === hidden && matches(p, query)) ?? []);
	const shown = $derived(list.slice(0, limit));
	const chosen = $derived(list.filter((p) => selected.has(p.key)));
	const all = $derived(shown.length > 0 && shown.every((p) => selected.has(p.key)));

	function toggle(key: string) {
		const next = new Set(selected);
		if (!next.delete(key)) next.add(key);
		selected = next;
	}
	async function attempt(action: () => Promise<unknown>) {
		try {
			await action();
			await load();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	async function accept(choices: AcceptChoice[]) {
		const results: AcceptResult[] = [];
		for (let i = 0; i < choices.length; i += STEP) results.push(...(await api.acceptFinds(choices.slice(i, i + STEP))));
		const names = new Map(data?.proposals.map((p) => [p.key, p.title]));
		const failed = results.filter((r) => r.error);
		const count = results.length - failed.length;
		await Promise.all([load(), workspace.refreshTree()]);
		workspace.notice = failed.length ? m.found_accepted_partly({ count, titles: failed.map((f) => names.get(f.key)).join(', ') }) : m.found_accepted({ count });
	}
	const ignore = (keys: string[], value: boolean) =>
		attempt(async () => {
			await api.ignoreFinds(keys, value);
			if (value) workspace.notice = m.found_ignored({ count: keys.length });
		});

	const icon = (p: Proposal) => pickIcon('', p.deviceType, workspace.typeById.get(p.typeId)?.icon);
	function kind(p: Proposal) {
		const type = workspace.typeById.get(p.typeId);
		if (!type) return p.typeId;
		return p.deviceType ? optionLabel(type, p.deviceType) : typeName(type);
	}
	const facts = (p: Proposal) => [p.on && m.found_on({ name: p.on }), p.detail, p.vendor && !p.detail && p.vendor].filter(Boolean).join(', ');
</script>

<svelte:head><title>{m.found()} – Racklore</title></svelte:head>

{#if !workspace.user?.admin}<NotFound />
{:else}
<div class="page">
	<div class="head"><h1>{m.found()}</h1><a class="button" href="/admin/sources">{m.sources()}</a></div>
	{#if error}<div class="alert stack" role="alert"><p>{error}</p><div><button onclick={load}>{m.retry()}</button></div></div>
	{:else if !data}<p class="muted" role="status">{m.loading()} …</p>
	{:else if !workspace.finds.sources}
		<section class="card empty"><p>{m.found_no_sources()}</p><p><a class="button primary" href="/admin/sources">{m.sources_setup()}</a></p></section>
	{:else}
		<p class="muted">{m.found_intro()}</p>
		{#if data.proposals.length}
			<div class="tools">
				<input type="search" bind:value={query} oninput={() => (limit = STEP)} placeholder={m.found_filter()} aria-label={m.found_filter()} />
				{#if ignored || hidden}<label class="check"><input type="checkbox" bind:checked={hidden} onchange={() => (selected = new Set())} />{m.found_show_ignored({ count: ignored })}</label>{/if}
			</div>
		{/if}
		{#if list.length}
			<div class="bar">
				<label class="check"><input type="checkbox" checked={all} indeterminate={!all && chosen.length > 0} onchange={() => (selected = all ? new Set() : new Set(shown.map((p) => p.key)))} />{m.found_select_all()}</label>
				{#if chosen.length}
					<div class="actions">
						{#if hidden}<button onclick={() => ignore(chosen.map((p) => p.key), false)}>{m.found_unignore()}</button>
						{:else}
							<button onclick={() => ignore(chosen.map((p) => p.key), true)}>{m.found_ignore()}</button>
							<button class="primary" onclick={() => (accepting = chosen)}>{m.found_accept_count({ count: chosen.length })}</button>
						{/if}
					</div>
				{/if}
			</div>
			<ul class="finds">
				{#each shown as p (p.key)}
					<li>
						<input type="checkbox" checked={selected.has(p.key)} onchange={() => toggle(p.key)} aria-label={m.found_select({ title: p.title })} />
						<TypeIcon name={icon(p)} tile />
						<div class="what">
							<strong>{p.title}</strong> <span class="tag">{kind(p)}</span>{#if !p.online} <span class="muted">{m.found_offline()}</span>{/if}
							<span class="facts">{#if p.ips.length}<span class="mono">{p.ips.slice(0, 3).join(', ')}{p.ips.length > 3 ? ' …' : ''}</span>{/if}<span class="muted">{facts(p)}</span></span>
							{#if p.match}<span class="match"><Icon name="check" size={14} />{m.found_matches()} <a href={nodeHref(workspace.byId.get(p.match.id) ?? { id: p.match.id, slug: '' })}>{p.match.title}</a> <span class="muted">({foundReason(p.reason)})</span></span>{/if}
						</div>
						<span class="muted from">{[...new Set(p.origins.map((o) => o.name))].join(', ')}</span>
						<div class="actions">
							{#if hidden}<button onclick={() => ignore([p.key], false)}>{m.found_unignore()}</button>
							{:else}
								<button class="quiet" onclick={() => ignore([p.key], true)} aria-label="{m.found_ignore()}: {p.title}">{m.found_ignore()}</button>
								<button onclick={() => (accepting = [p])} aria-label="{m.found_accept()}: {p.title}">{m.found_accept()}</button>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
			{#if list.length > limit}<p><button onclick={() => (limit += STEP)}>{m.found_more({ count: list.length - limit })}</button></p>{/if}
		{:else}<p class="none">{query || hidden ? m.found_no_match() : m.found_none()}</p>{/if}

		<div class="grid">
			{#if data.deviations.length}
				<section class="card">
					<h2>{m.found_deviations()}</h2><p class="muted">{m.found_deviations_text()}</p>
					<ul class="lines">
						{#each data.deviations as d (d.entry.id + d.key)}
							{const text = $derived(describeFound(workspace.typeById.get(d.entry.typeId), d.key, d.found, getLocale()))}
							<li><div><a href={nodeHref(workspace.byId.get(d.entry.id) ?? { id: d.entry.id, slug: '' })}>{d.entry.title}</a><br /><span class="muted">{text.label}. {m.found_value({ value: text.value })}</span></div>
								<button onclick={() => attempt(() => api.adoptFind(d.entry.id, d.key))} aria-label="{d.entry.title}, {m.found_adopt_label({ field: text.label })}">{m.found_adopt()}</button></li>
						{/each}
					</ul>
				</section>
			{/if}
			{#if data.missing.length}
				<section class="card">
					<h2>{m.found_missing()}</h2><p class="muted">{m.found_missing_text()}</p>
					<ul class="lines">{#each data.missing as x (x.entry.id)}<li><a href={nodeHref(workspace.byId.get(x.entry.id) ?? { id: x.entry.id, slug: '' })}>{x.entry.title}</a><span class="muted">{m.found_missing_since({ when: formatRelative(x.since, getLocale()) })}</span></li>{/each}</ul>
				</section>
			{/if}
			{#if data.issues.length}<section class="card"><h2>{m.found_issues()}</h2><FindIssues issues={data.issues} /></section>{/if}
		</div>
	{/if}
</div>
{/if}
{#if accepting}<FindDialog finds={accepting} onaccept={accept} onclose={() => (accepting = null)} />{/if}

<style>
	.page { max-width: 1160px; margin-inline: auto; padding: 24px 32px 48px; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 6px; }
	.empty { display: grid; gap: 14px; max-width: 60ch; margin-top: 16px; }
	.tools { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 18px; margin: 16px 0 6px; }
	.tools input[type='search'] { flex: 0 1 340px; }
	.check { display: flex; align-items: center; gap: 8px; margin: 0; color: var(--text); font-size: 13.5px; }
	.bar { position: sticky; top: 0; z-index: 2; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; min-height: 48px; padding-left: 4px; background: var(--bg); }
	.finds { border-top: 1px solid var(--line); }
	.finds li { display: grid; grid-template-columns: auto auto minmax(0, 1fr) minmax(0, 160px) auto; align-items: center; gap: 6px 12px; padding: 9px 4px; border-bottom: 1px solid var(--line); }
	.what { overflow-wrap: anywhere; }
	.facts { display: flex; flex-wrap: wrap; gap: 0 12px; font-size: 13.5px; }
	.match { display: flex; flex-wrap: wrap; align-items: center; gap: 0 5px; font-size: 13.5px; }
	.match > :global(svg) { color: var(--ok); }
	.from { font-size: 13px; overflow-wrap: anywhere; }
	.none { margin-top: 18px; }
	.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); align-items: start; gap: 18px; margin-top: 26px; }
	.lines li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 14px; padding: 7px 0; overflow-wrap: anywhere; }
	.lines li > div { flex: 1 1 200px; }
	.lines li + li { border-top: 1px solid var(--line); }
	@container main (width < 720px) {
		.page { padding: 16px 16px 40px; }
		.finds li { grid-template-columns: auto auto minmax(0, 1fr); }
		.from, .finds .actions { grid-column: 3; }
	}
</style>
