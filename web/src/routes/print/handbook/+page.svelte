<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { api, ApiError, type Handbook } from '#lib/api/client.ts';
	import BootOrder from '#lib/components/BootOrder.svelte';
	import PlanImage from '#lib/components/PlanImage.svelte';
	import Prose from '#lib/components/Prose.svelte';
	import { download } from '#lib/graph/export.ts';
	import { asOf, cableTable, chapters, chapterTitle, deviceTable, handbookMarkdown, networkTables, outageList, serviceTable, type Chapter, type Table } from '#lib/handbook.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { theme } from '#lib/theme.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	const chosen = new SvelteSet<Chapter>(chapters);
	let book = $state.raw<Handbook | null>(null);
	let tags = $state.raw<string[]>([]);
	let tag = $state('');
	let identifiers = $state(false);
	let busy = $state(false);
	let error = $state('');

	const risky = $derived(chosen.has('guides') ? (book?.guides.filter((g) => g.secrets) ?? []) : []);
	const outages = $derived(book && outageList(book));

	onMount(() => {
		// Auf Papier immer hell. Die gespeicherte Einstellung bleibt unberührt.
		const before = theme.light;
		theme.show(true);
		void start();
		return () => theme.show(before);
	});
	async function start() {
		try {
			const [user, all] = await Promise.all([api.me(), api.tags(), workspace.load()]);
			workspace.user = user;
			tags = all;
			await load();
		} catch (e) {
			fail(e);
		}
	}
	function fail(e: unknown) {
		if (e instanceof ApiError && e.status === 401) void goto('/login?next=%2Fprint%2Fhandbook');
		else error = errorText(e);
	}
	let request = 0;
	async function load() {
		const mine = ++request;
		busy = true;
		error = '';
		try {
			const next = await api.handbook({ tag, identifiers });
			if (mine === request) book = next;
		} catch (e) {
			if (mine === request) fail(e);
		} finally {
			if (mine === request) busy = false;
		}
	}
	const toggle = (c: Chapter) => void (chosen.has(c) ? chosen.delete(c) : chosen.add(c));
	const save = () => download(new Blob([handbookMarkdown(book!, chosen)], { type: 'text/markdown;charset=utf-8' }), `${m.handbook_file()}-${book!.createdAt.slice(0, 10)}.md`);
</script>

<svelte:head><title>{m.handbook()} – Racklore</title></svelte:head>

{#snippet table(t: Table, empty: string)}
	{#if t.rows.length}
		<div class="scroll"><table>
			<thead><tr>{#each t.head as h, i (i)}<th scope="col">{h}</th>{/each}</tr></thead>
			<tbody>{#each t.rows as row, i (i)}<tr>{#each row as cell, j (j)}{#if j === 0}<th scope="row">{cell}</th>{:else}<td>{cell}</td>{/if}{/each}</tr>{/each}</tbody>
		</table></div>
	{:else}<p class="muted">{empty}</p>{/if}
{/snippet}

<div class="layout">
	<aside>
		<a href="/">{m.overview()}</a>
		<p class="muted">{m.handbook_text()}</p>
		<fieldset>
			<legend>{m.handbook_chapters()}</legend>
			{#each chapters as c (c)}<label><input type="checkbox" checked={chosen.has(c)} onchange={() => toggle(c)} />{chapterTitle[c]()}</label>{/each}
		</fieldset>
		<fieldset>
			<legend>{m.handbook_options()}</legend>
			<label><input type="checkbox" bind:checked={identifiers} onchange={load} />{m.handbook_identifiers()}</label>
			{#if tags.length}
				<label class="pick" for="handbook-tag">{m.handbook_tag()}</label>
				<select id="handbook-tag" bind:value={tag} onchange={load}><option value="">{m.handbook_tag_none()}</option>{#each tags as t (t)}<option value={t}>{t}</option>{/each}</select>
			{/if}
		</fieldset>
		{#if risky.length}
			<div class="alert" role="alert"><p>{m.handbook_secrets()}</p><ul>{#each risky as g (g.id)}<li><a href="/e/{g.id}">{g.title}</a></li>{/each}</ul></div>
		{/if}
		<div class="stack">
			<button class="primary" onclick={() => print()} disabled={!book || busy || !chosen.size}>{m.print()}</button>
			<button onclick={save} disabled={!book || busy || !chosen.size}>{m.handbook_markdown()}</button>
			<p class="muted small">{m.print_hint()}</p>
		</div>
	</aside>

	<main aria-busy={busy}>
		{#if error}<div class="alert stack" role="alert"><p>{error}</p><div><button onclick={book ? load : start}>{m.retry()}</button></div></div>{/if}
		{#if book}
			<header>
				<h1>{m.handbook()}</h1>
				<p>{asOf(book)}</p>
				<p class="muted">{m.handbook_private()}</p>
				{#if book.incomplete}<p class="gap">{m.handbook_incomplete()}</p>{/if}
			</header>
			{#each chapters.filter((c) => chosen.has(c)) as c (c)}
				<section aria-labelledby="chapter-{c}">
					<h2 id="chapter-{c}">{chapterTitle[c]()}</h2>
					{#if c === 'boot'}
						<p class="lead">{m.boot_text()}</p>
						<BootOrder given={book.boot} />
					{:else if c === 'plan'}
						{#if book.topology.stations.length}<PlanImage data={book.topology} />{/if}
						{@render table(cableTable(book), m.cables_none())}
					{:else if c === 'addresses'}
						{#each networkTables(book) as n (n.id)}
							<h3>{n.title}</h3>
							{#if n.facts}<p class="lead">{n.facts}</p>{/if}
							{@render table(n.table, m.network_no_addresses())}
						{:else}<p class="muted">{m.network_empty()}</p>{/each}
					{:else if c === 'devices'}{@render table(deviceTable(book), m.handbook_devices_empty())}
					{:else if c === 'services'}{@render table(serviceTable(book), m.handbook_services_empty())}
					{:else if c === 'outages' && outages}
						{#each outages.notes as note (note)}<p class="muted">{note}</p>{/each}
						{#each outages.affected as o (o.id)}
							<div class="outage">
								<h3>{o.title}</h3>
								<dl>{#each o.effects as e (e.label)}<dt>{e.label}</dt><dd>{e.titles}</dd>{/each}</dl>
								{#if o.hidden}<p class="muted">{m.impact_hidden({ count: o.hidden })}</p>{/if}
							</div>
						{/each}
						{#if outages.calm}<p class="calm">{outages.calm}</p>{/if}
					{:else if c === 'guides'}
						{#each book.guides as g (g.id)}
							<article><h3>{g.title}</h3><Prose html={g.html} /></article>
						{:else}<p class="muted">{m.handbook_guides_empty()}</p>{/each}
					{/if}
				</section>
			{:else}<p class="muted">{m.handbook_nothing()}</p>{/each}
		{:else if !error}<p class="muted" role="status">{m.loading()} …</p>{/if}
	</main>
</div>

<style>
	.layout { display: grid; grid-template-columns: 290px minmax(0, 1fr); min-height: 100%; }
	aside { position: sticky; top: 0; display: grid; align-content: start; gap: 18px; max-height: 100vh; padding: 24px 22px; overflow-y: auto; }
	fieldset { display: grid; gap: 7px; min-width: 0; margin: 0; padding: 0; border: 0; }
	legend { margin-bottom: 8px; padding: 0; font-weight: 600; }
	fieldset label:not(.pick) { display: flex; align-items: center; gap: 9px; margin: 0; color: var(--text); font-size: 14px; }
	.pick { margin: 6px 0 -3px; }
	aside .alert ul { margin-top: 6px; }
	.small { font-size: 12.5px; }
	main { padding: 40px 48px 64px; background: var(--panel); }
	main > * { max-width: 960px; margin-inline: auto; }
	main[aria-busy='true'] { opacity: 0.6; }
	header { display: grid; gap: 4px; }
	header h1 { font-size: 30px; }
	.gap { font-weight: 600; }
	section { margin-top: 44px; }
	section > h2 { margin-bottom: 12px; padding-bottom: 8px; border-bottom: 2px solid var(--text); font-size: 20px; }
	h3 { margin: 22px 0 6px; }
	.lead { margin-bottom: 12px; }
	.scroll { overflow-x: auto; }
	table { width: 100%; border-collapse: collapse; font-size: 13px; }
	th, td { padding: 6px 14px 6px 0; border-bottom: 1px solid var(--line); text-align: left; vertical-align: top; overflow-wrap: break-word; }
	thead th { color: var(--muted); font-weight: 500; }
	tbody th { font-weight: 600; }
	dl { display: grid; grid-template-columns: 170px minmax(0, 1fr); gap: 4px 14px; }
	dt { color: var(--muted); }
	dd { overflow-wrap: anywhere; }
	article { margin-bottom: 30px; }
	.calm { margin-top: 22px; }
	article h3 { font-size: 18px; }
	/* Überschriften im Text bleiben kleiner als der Titel der Anleitung. */
	article :global(.prose h1) { font-size: 16px; }
	article :global(.prose h2) { font-size: 15px; }
	article :global(.prose :is(h3, h4, h5, h6)) { font-size: 14px; }
	@media (width < 860px) {
		.layout { grid-template-columns: minmax(0, 1fr); }
		aside { position: static; max-height: none; }
		main { padding: 24px 18px 48px; }
		dl { grid-template-columns: minmax(0, 1fr); }
		dd { margin-bottom: 6px; }
	}
	@media print {
		aside, main :global(.copy) { display: none; }
		.layout { display: block; }
		main { padding: 0; background: none; }
		main > * { max-width: none; }
		section { margin-top: 0; }
		/* Jedes Kapitel lässt sich einzeln abheften und ersetzen. */
		section + section { break-before: page; }
		section:first-of-type { margin-top: 24px; }
		.scroll { overflow: visible; }
		table { font-size: 11px; }
		h2, h3 { break-after: avoid; }
		tr, .outage { break-inside: avoid; }
		main :global(.prose) { max-width: none; font-size: 13px; }
		main :global(.prose pre) { white-space: pre-wrap; }
		main :global(.prose :is(pre, img, tr, .callout)) { break-inside: avoid; }
	}
</style>
