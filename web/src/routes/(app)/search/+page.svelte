<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type Hit, type SearchQuery } from '#lib/api/client.ts';
	import Icon from '#lib/components/Icon.svelte';
	import Led from '#lib/components/Led.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { errorText, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { ancestors, folderOptions } from '#lib/tree.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	const LIMIT = 30;
	const filters = ['kind', 'type', 'status', 'tag', 'folder'] as const;
	const params = $derived(page.url.searchParams);
	const query = $derived<SearchQuery>({ q: params.get('q') ?? '', ...Object.fromEntries(filters.map((f) => [f, params.get(f) ?? ''])) });
	const folders = $derived(folderOptions(workspace.children, '', true));

	let hits = $state.raw<Hit[]>([]);
	let more = $state(false);
	let loading = $state(true);
	let error = $state('');
	let tags = $state.raw<string[]>([]);
	onMount(async () => {
		try {
			tags = await api.tags();
		} catch (e) {
			error = errorText(e);
		}
	});

	let request = 0;
	async function load(q: SearchQuery, offset = 0) {
		const mine = ++request;
		loading = true;
		try {
			const r = await api.search({ ...q, limit: LIMIT, offset });
			if (mine !== request) return; // Antwort auf eine überholte Eingabe
			hits = offset ? [...hits, ...r.hits] : r.hits;
			more = r.more;
			error = '';
		} catch (e) {
			if (mine === request) error = errorText(e);
		} finally {
			if (mine === request) loading = false;
		}
	}
	$effect(() => void load(query));

	// Suche und Filter stehen in der Adresse, damit sie sich teilen und zurückblättern lassen.
	function set(key: string, value: string) {
		const next = new URLSearchParams(params.toString());
		if (value) next.set(key, value);
		else next.delete(key);
		void goto(`/search?${next}`, { replace: true, reset: false });
	}
	let timer: ReturnType<typeof setTimeout>;
	function typed(value: string) {
		clearTimeout(timer);
		timer = setTimeout(() => set('q', value.trim()), 180);
	}

	const href = (h: Hit) => (h.kind === 'folder' ? `/f/${h.id}` : h.kind === 'file' ? `/files/${h.id}` : `/e/${h.id}/${encodeURIComponent(h.slug)}`);
	const icon = (h: Hit) => (h.kind === 'folder' || h.kind === 'file' ? h.kind : workspace.icon(h));
	const path = (h: Hit) => ancestors(workspace.byId, h.id).map((n) => n.title).join(' / ');
	const focus = (el: HTMLInputElement) => el.focus();
</script>

<svelte:head><title>{m.search()} – Racklore</title></svelte:head>

<div class="page">
	<h1 class="visually-hidden">{m.search()}</h1>
	<input type="search" class="query" value={query.q} oninput={(e) => typed(e.currentTarget.value)} {@attach focus} aria-label={m.search()} placeholder={m.search()} maxlength="200" />
	<div class="filters">
		<select aria-label={m.search_kind()} value={query.kind} onchange={(e) => set('kind', e.currentTarget.value)}>
			<option value="">{m.search_all()}</option><option value="entry">{m.entries()}</option><option value="folder">{m.folders()}</option><option value="file">{m.files()}</option>
		</select>
		<select aria-label={m.type()} value={query.type} onchange={(e) => set('type', e.currentTarget.value)}>
			<option value="">{m.search_type()}</option>
			{#each workspace.types as t (t.id)}<option value={t.id}>{typeName(t)}</option>{/each}
		</select>
		<select aria-label={m.status()} value={query.status} onchange={(e) => set('status', e.currentTarget.value)}>
			<option value="">{m.search_status()}</option>
			{#each ['planned', 'active', 'maintenance', 'offline', 'retired'] as s (s)}<option value={s}>{statusLabel(s)}</option>{/each}
		</select>
		<select aria-label={m.tags()} value={query.tag} onchange={(e) => set('tag', e.currentTarget.value)}>
			<option value="">{m.search_tag()}</option>
			{#if query.tag && !tags.includes(query.tag)}<option value={query.tag}>{query.tag}</option>{/if}
			{#each tags as t (t)}<option value={t}>{t}</option>{/each}
		</select>
		<select aria-label={m.folder()} value={query.folder} onchange={(e) => set('folder', e.currentTarget.value)}>
			<option value="">{m.search_folder()}</option>
			{#each folders as f (f.id)}<option value={f.id}>{'\u2003'.repeat(f.level)}{f.title}</option>{/each}
		</select>
	</div>

	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	{#if !loading && !error && hits.length === 0}<p role="status">{m.search_none()}</p>{/if}
	{#if hits.length && !filters.some((f) => query[f]) && !query.q}<h2>{m.search_recent()}</h2>{/if}
	<ul>
		{#each hits as h (h.id)}
			<li>
				<a href={href(h)}>
					<Icon name={icon(h)} />
					<span class="title">{h.title}</span>
					{#if h.status}<Led status={h.status} label />{/if}
					<span class="muted where">{path(h)}</span>
					<span class="muted when">{formatRelative(h.updatedAt, getLocale())}</span>
					{#if h.snippet.length}
						<span class="muted snippet">{#each h.snippet as s, i (i)}{#if s.hit}<mark>{s.text}</mark>{:else}{s.text}{/if}{/each}</span>
					{/if}
				</a>
			</li>
		{/each}
	</ul>
	{#if more}<p><button onclick={() => load(query, hits.length)} disabled={loading}>{m.search_more()}</button></p>{/if}
</div>

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	.query { min-height: 40px; font-size: 17px; }
	.filters { display: flex; flex-wrap: wrap; gap: 8px; margin: 10px 0 18px; }
	.filters select { flex: 1 1 130px; width: auto; }
	h2 { margin-bottom: 6px; }
	.alert { margin-bottom: 12px; }
	li a { display: grid; grid-template-columns: 16px auto auto minmax(0, 1fr) auto; align-items: center; gap: 2px 10px; padding: 7px 6px; border-bottom: 1px solid var(--line); text-decoration: none; }
	li a:hover { background: var(--panel); }
	li a > :global(svg) { color: var(--muted); }
	.title { font-weight: 500; overflow-wrap: anywhere; }
	.where { grid-column: 4; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 12.5px; }
	.when { grid-column: 5; font-size: 12.5px; }
	.snippet { grid-column: 2 / -1; font-size: 13px; overflow-wrap: anywhere; }
	mark { background: none; color: var(--accent); font-weight: 600; }
	p button { margin-top: 12px; }
	@container main (width < 640px) { li a { grid-template-columns: 16px minmax(0, 1fr) auto; } .where { grid-column: 2; } .when { grid-column: 3; } }
</style>
