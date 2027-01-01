<script lang="ts">
	import { onMount } from 'svelte';
	import { plain } from '#lib/about.ts';
	import { api, type Conflicts, type Shelf, type TreeNode } from '#lib/api/client.ts';
	import CarrierRack from '#lib/components/CarrierRack.svelte';
	import ConflictList from '#lib/components/ConflictList.svelte';
	import Dashboard from '#lib/components/Dashboard.svelte';
	import FirstSteps from '#lib/components/FirstSteps.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Inventory from '#lib/components/Inventory.svelte';
	import NodeList from '#lib/components/NodeList.svelte';
	import { conflictCount, fewer } from '#lib/conflicts.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';

	const SHOWN = 6;
	const MANY = 100;
	let shelf = $state.raw<Shelf | null>(null);
	let backupTrouble = $state(false);
	let newer = $state('');
	let found = $state.raw<{ conflicts: Conflicts; overdue: number; secrets: number } | null>(null);

	async function attempt(action: () => Promise<void>) {
		try {
			await action();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	let ready = $state(!workspace.user?.admin); // sonst blitzt die allgemeine Begrüßung vor den ersten Schritten auf
	onMount(() => {
		void attempt(() => workspace.refreshSteps()).then(() => (ready = true));
		void attempt(async () => void (shelf = await api.shelf()));
		if (workspace.user?.admin) void attempt(async () => { const b = await api.backups(); backupTrouble = !b.running && (!!b.error || b.overdue); });
		if (workspace.user?.admin) void attempt(async () => void (newer = (await api.about()).updates?.newer?.version ?? ''));
		void attempt(async () => {
			const [conflicts, overdue, secrets] = await Promise.all([api.conflicts(), api.overdue(MANY), api.secretHints()]);
			found = { conflicts, overdue: overdue.length, secrets: secrets.length };
		});
	});

	const entries = $derived(workspace.nodes.filter((n) => n.kind === 'entry'));
	const recent = $derived([...entries].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)).slice(0, 8));
	const down = (id: string) => workspace.checks.get(id)?.state === 'down' && workspace.checks.get(id)?.enabled;
	const troubled = (n: TreeNode) => n.status === 'offline' || n.status === 'maintenance' || !!down(n.id);
	const attention = $derived(entries.filter(troubled).sort((a, b) => Number(down(b.id) ?? false) - Number(down(a.id) ?? false)));
	const conflicts = $derived(found ? conflictCount(found.conflicts) : 0);
	const summary = $derived([
		{ count: attention.filter((n) => n.status === 'offline' || down(n.id)).length, text: m.sum_down, bad: true },
		{ count: attention.filter((n) => n.status === 'maintenance' && !down(n.id)).length, text: m.sum_maintenance },
		{ count: conflicts, text: m.sum_conflicts }
	].filter((s) => s.count));
	const fine = $derived(found !== null && !attention.length && !conflicts && !found.overdue && !found.secrets && !backupTrouble && !workspace.finds.open && !workspace.finds.failing);
	const count = (n: number) => (n === MANY ? `${MANY}+` : String(n));
</script>

<svelte:head><title>{m.overview()} – Racklore</title></svelte:head>

<div class="page">
	<div class="title"><h1>{m.overview()}</h1>{#if summary.length}<p>{#each summary as s (s.text)}<span class={{ bad: s.bad }}>{s.text({ count: s.count })}</span>{/each}</p>{/if}{#if entries.length}<span class="boot"><a class="button" href="/boot-order"><Icon name="power" />{m.boot()}</a><a class="button" href="/print/handbook"><Icon name="guide" />{m.handbook()}</a></span>{/if}</div>
	{#if newer}<p class="card newer"><Icon name="download" /><a href="/about">{m.updates_newer({ version: plain(newer) })}</a></p>{/if}
	{#if workspace.steps?.shown}<FirstSteps steps={workspace.steps} />{/if}
	{#if entries.length === 0}
		{#if ready && !workspace.steps?.shown}<section class="card welcome">
			<h2>{m.welcome_title()}</h2>
			<p class="muted">{m.welcome_text()}</p>
			<p><a class="button" href="/transfer"><Icon name="swap" />{m.transfer()}</a></p>
		</section>{/if}
	{:else}
		<div class="grid">
			<div class="column">
				<section aria-labelledby="racks"><h2 id="racks">{m.racks_title()}</h2><CarrierRack {entries} {troubled} /></section>
				<section class="card">
					<h2>{m.recent()}</h2>
					<NodeList nodes={recent} />
				</section>
			</div>
			<div class="column">
				<section class="card">
					<h2>{m.attention()}</h2>
					{#if fine}
						<p class="fine"><Icon name="check" size={20} /><span><strong>{m.all_good()}</strong><br /><span class="muted">{m.all_good_text()}</span></span></p>
					{:else}
						{#if backupTrouble}<p class="alert"><a href="/admin/backups">{m.backup_trouble()}</a></p>{/if}
						{#if workspace.finds.failing}<p class="alert"><a href="/admin/sources">{m.found_failing({ count: workspace.finds.failing })}</a></p>{/if}
						{#if attention.length}<NodeList nodes={attention.slice(0, SHOWN)} brief />{/if}
						{#if attention.length > SHOWN}<p class="more"><a href="/views?as=board">{m.show_all({ count: attention.length })}</a></p>{/if}
						{#if found && conflicts}
							<h3>{m.conflicts()}</h3>
							<ConflictList conflicts={fewer(found.conflicts, SHOWN)} />
						{/if}
						{#if workspace.finds.open}<p class="more"><a href="/found">{m.found_open({ count: workspace.finds.open })}</a></p>{/if}
						{#if found?.overdue}<p class="more"><a href="/checks">{m.overdue_count({ count: count(found.overdue) })}</a></p>{/if}
						{#if found?.secrets}<p class="more"><a href="/checks">{m.secrets_entries({ count: found.secrets })}</a></p>{/if}
					{/if}
				</section>
				{#if shelf?.favorites.length}<section class="card"><h2>{m.favorites()}</h2><NodeList nodes={shelf.favorites} brief /></section>{/if}
				<Inventory {entries} />
				{#if shelf?.recent.length}<section class="card"><h2>{m.recent_viewed()}</h2><NodeList nodes={shelf.recent.slice(0, 5)} brief /></section>{/if}
			</div>
		</div>
		<div class="pinned"><Dashboard /></div>
	{/if}
</div>

<style>
	.page { max-width: 1320px; margin-inline: auto; padding: 24px 32px 48px; }
	.title { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 18px; margin-bottom: 20px; }
	.title p { display: flex; flex-wrap: wrap; gap: 4px 14px; color: var(--muted); }
	.newer { display: flex; align-items: center; gap: 10px; margin-bottom: 18px; padding-block: 12px; }
	.boot { display: flex; flex-wrap: wrap; gap: 8px; margin-left: auto; }
	.title .bad { color: var(--bad); font-weight: 600; }
	section:not(.card) > h2 { margin-bottom: 10px; }
	h3 { margin: 18px 0 2px; color: var(--muted); font-size: 13px; font-weight: 500; }
	.grid { display: grid; grid-template-columns: minmax(0, 1.9fr) minmax(0, 1fr); align-items: start; gap: 18px; }
	.column, .pinned { display: grid; gap: 18px; min-width: 0; }
	.pinned { margin-top: 18px; }
	.more { margin-top: 10px; }
	.fine { display: flex; gap: 12px; }
	.fine > :global(svg) { margin-top: 1px; color: var(--ok); }
	.welcome { display: grid; gap: 12px; max-width: 60ch; padding: 28px; }
	.welcome h2 { margin: 0; font-size: 18px; }
	@container main (width < 900px) { .grid { grid-template-columns: minmax(0, 1fr); } }
	@media (width < 720px) { .page { padding: 16px 16px 40px; } }
</style>
