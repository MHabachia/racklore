<script lang="ts">
	import { onMount } from 'svelte';
	import { links, plain, releasePage, released, updateSteps } from '#lib/about.ts';
	import { api, type About, type Updates } from '#lib/api/client.ts';
	import Brand from '#lib/components/Brand.svelte';
	import CopyButton from '#lib/components/CopyButton.svelte';
	import { formatMoment } from '#lib/format.ts';
	import { errorText, updateError } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let about = $state.raw<About | null>(null);
	let updates = $state.raw<Updates | null>(null);
	let error = $state('');
	let searching = $state(false);
	let saving = $state(false);

	const target = $derived(about && links(about.version));
	const stack = [
		[m.about_stack_server(), 'Go'],
		[m.about_stack_web(), 'SvelteKit, Svelte, TypeScript'],
		[m.about_stack_db(), 'SQLite, PostgreSQL'],
		[m.about_stack_run(), 'Docker (amd64, arm64)']
	];

	async function attempt(run: () => Promise<unknown>) {
		error = '';
		try {
			await run();
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(() => void attempt(async () => {
		about = await api.about();
		updates = about.updates ?? null;
	}));

	async function search() {
		searching = true;
		await attempt(async () => (updates = await api.checkUpdates()));
		searching = false;
	}
	async function setAuto(box: HTMLInputElement) {
		saving = true;
		await attempt(async () => (updates = await api.setUpdates(box.checked)));
		box.checked = updates?.auto ?? false; // nach einem Fehler gilt der alte Stand
		saving = false;
	}
</script>

<svelte:head><title>{m.about()} – Racklore</title></svelte:head>

<div class="page">
	<h1>{m.about()}</h1>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	<section class="card">
		<Brand size={40} />
		<p>{m.about_text()}</p>
		{#if about && target}
			<p>{m.about_version()} <strong class="mono">{released(about.version) ? plain(about.version) : m.about_own_build({ version: about.version })}</strong></p>
			<ul class="links">
				<li><a href={target.repo} target="_blank" rel="noopener noreferrer">GitHub</a></li>
				<li><a href={target.changes} target="_blank" rel="noopener noreferrer">{m.about_changes()}</a></li>
				<li><a href={target.handbook} target="_blank" rel="noopener noreferrer">{m.about_handbook()}</a></li>
				<li><a href={target.issues} target="_blank" rel="noopener noreferrer">{m.about_issues()}</a></li>
				<li><a href={target.license} target="_blank" rel="noopener noreferrer">{m.about_license()}</a></li>
			</ul>
		{/if}
	</section>

	{#if updates}
		<section class="card" aria-labelledby="updates">
			<h2 id="updates">{m.updates()}</h2>
			<div role="status">
				{#if searching}<p>{m.updates_searching()} …</p>
				{:else}
					{#if updates.error}<p class="alert">{m.updates_failed({ reason: updateError(updates.error) })}</p>{/if}
					{#if updates.newer}
						<p><strong>{m.updates_newer({ version: plain(updates.newer.version) })}</strong> <span class="muted">{formatMoment(updates.newer.publishedAt, getLocale())}</span></p>
					{:else if updates.checkedAt && !updates.error}<p>{m.updates_current()}</p>{/if}
					<p class="muted">{updates.checkedAt ? m.updates_checked({ when: formatMoment(updates.checkedAt, getLocale()) }) : m.updates_never()}</p>
				{/if}
			</div>
			{#if updates.newer}
				<p><a href={releasePage(updates.newer.version)} target="_blank" rel="noopener noreferrer">{m.updates_read()}</a></p>
				<p>{m.updates_how()}</p>
				<ol>
					{#each updateSteps as step (step)}<li><code>{step}</code><CopyButton value={step} /></li>{/each}
				</ol>
				<p class="muted">{m.updates_pinned()}</p>
			{/if}
			<div><button onclick={search} disabled={searching}>{m.updates_search()}</button></div>
			<label class="check"><input type="checkbox" checked={updates.auto} disabled={saving} onchange={(e) => setAuto(e.currentTarget)} aria-describedby="updates-note" />{m.updates_auto()}</label>
			<p id="updates-note" class="muted">{m.updates_privacy()}</p>
		</section>
	{/if}

	<section class="card" aria-labelledby="stack">
		<h2 id="stack">{m.about_stack()}</h2>
		<dl>{#each stack as [name, value] (name)}<div><dt>{name}</dt><dd>{value}</dd></div>{/each}</dl>
	</section>
</div>

<style>
	.page { display: grid; gap: 18px; max-width: 860px; margin-inline: auto; padding: 24px 32px 48px; }
	section { display: grid; gap: 12px; min-width: 0; }
	section h2 { margin: 0; }
	section p { max-width: 72ch; }
	.links { display: flex; flex-wrap: wrap; gap: 6px 18px; margin: 0; padding: 0; list-style: none; }
	ol { display: grid; gap: 6px; margin: 0; padding: 10px 12px 10px 32px; border-radius: var(--radius); background: var(--bg); }
	code { overflow-wrap: anywhere; user-select: all; }
	dl { display: grid; gap: 6px; margin: 0; }
	dl div { display: grid; grid-template-columns: 140px minmax(0, 1fr); gap: 12px; }
	dt { color: var(--muted); }
	dd { margin: 0; }
	@media (width < 720px) { .page { padding: 16px 16px 40px; } }
</style>
