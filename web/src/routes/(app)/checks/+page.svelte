<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Check, type Conflicts, type FindIssue, type Hinted, type Overdue } from '#lib/api/client.ts';
	import CertNote from '#lib/components/CertNote.svelte';
	import ConflictPanel from '#lib/components/ConflictPanel.svelte';
	import FindIssues from '#lib/components/FindIssues.svelte';
	import Reach from '#lib/components/Reach.svelte';
	import { conflictCount } from '#lib/conflicts.ts';
	import { formatRelative } from '#lib/format.ts';
	import { formatShare } from '#lib/history.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	const PAGE = 200;
	let conflicts = $state.raw<Conflicts | null>(null);
	let overdue = $state.raw<Overdue[] | null>(null);
	let secrets = $state.raw<Hinted[] | null>(null);
	let issues = $state.raw<FindIssue[]>([]);
	let error = $state('');

	const checks = $derived([...workspace.checks.values()].sort((a, b) => rank(a) - rank(b)));
	const rank = (c: Check) => (!c.enabled ? 3 : c.state === 'up' && c.certWarning ? 1 : ({ down: 0, unknown: 1, up: 2 }[c.state] ?? 1));

	async function load() {
		error = '';
		try {
			[conflicts, overdue, secrets] = await Promise.all([api.conflicts(), api.overdue(PAGE), api.secretHints(), workspace.refreshChecks(), workspace.refreshFinds()]);
			issues = workspace.finds.issues ? (await api.finds()).issues : [];
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	async function review(id: string) {
		try {
			await api.markReviewed(id);
			overdue = overdue?.filter((o) => o.entry.id !== id) ?? null;
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

<svelte:head><title>{m.checks()} – Racklore</title></svelte:head>

<div class="page">
	<h1>{m.checks()}</h1>
	{#if error}<div class="alert stack" role="alert"><p>{error}</p><div><button onclick={load}>{m.retry()}</button></div></div>
	{:else if !conflicts}<p class="muted" role="status">{m.loading()} …</p>
	{:else}
		<div class="grid">
		<section class="card">
			<h2>{m.conflicts()}</h2>
			{#if !conflictCount(conflicts)}<p class="muted">{m.conflicts_none()}</p>{/if}
			<ConflictPanel {conflicts} onchanged={async () => void (conflicts = await api.conflicts())} />
		</section>
		{#if issues.length}<section class="card"><h2>{m.found_issues()}</h2><FindIssues {issues} /></section>{/if}
		<section class="card">
			<h2>{m.check()}</h2>
			{#if checks.length}
				<ul>{#each checks as c (c.entryId)}<li><a href={nodeHref({ id: c.entryId, slug: c.slug })}>{c.title}</a><Reach check={c} />{#if c.uptime !== undefined}<span class="muted">{m.uptime_month({ share: formatShare(c.uptime, getLocale()) })}</span>{/if}<CertNote check={c} /></li>{/each}</ul>
			{:else}<p class="muted">{m.checks_none()}</p>{/if}
		</section>
		<section class="card">
			<h2>{m.secrets_page()}</h2>
			{#if secrets?.length}
				<p class="muted">{m.secrets_text()}</p>
				<ul>{#each secrets as s (s.entry.id)}<li><a href={nodeHref(s.entry)}>{s.entry.title}</a><span class="muted">{m.secrets_count({ count: s.count })}</span></li>{/each}</ul>
			{:else}<p class="muted">{m.secrets_none()}</p>{/if}
		</section>
		<section class="card">
			<h2>{m.review_page()}</h2>
			{#if overdue?.length}
				<ul>
					{#each overdue as o (o.entry.id)}
						<li><a href={nodeHref(o.entry)}>{o.entry.title}</a><span class="muted">{m.review_since({ when: formatRelative(o.since, getLocale()) })}</span>
							{#if o.entry.canEdit}<button onclick={() => review(o.entry.id)}>{m.review_mark()}</button>{/if}</li>
					{/each}
				</ul>
				{#if overdue.length === PAGE}<p class="muted">{m.review_more({ count: PAGE })}</p>{/if}
			{:else}<p class="muted">{m.review_none()}</p>{/if}
		</section>
		</div>
	{/if}
</div>

<style>
	.page { max-width: 1320px; margin-inline: auto; padding: 24px 32px 48px; }
	.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 18px; margin-top: 20px; }
	h2 { margin-bottom: 8px; }
	li { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 14px; min-height: 38px; padding: 4px 0; }
	li + li { border-top: 1px solid var(--line); }
	li > a { flex: 1 1 200px; font-weight: 500; overflow-wrap: anywhere; }
</style>
