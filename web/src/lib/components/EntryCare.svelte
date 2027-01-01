<script lang="ts">
	import { api, type Conflicts, type Entry } from '#lib/api/client.ts';
	import { conflictCount } from '#lib/conflicts.ts';
	import { formatMoment, formatRelative } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import AllowHint from './AllowHint.svelte';
	import CertNote from './CertNote.svelte';
	import CheckDialog from './CheckDialog.svelte';
	import CheckHistory from './CheckHistory.svelte';
	import ConflictPanel from './ConflictPanel.svelte';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import Reach from './Reach.svelte';

	let { entry, onchanged }: { entry: Entry; onchanged: () => Promise<void> } = $props();
	const uid = $props.id();
	let conflicts = $state.raw<Conflicts | null>(null);
	let configuring = $state(false);

	const check = $derived(workspace.checks.get(entry.id));
	const due = $derived(!!entry.review.dueAt && Date.parse(entry.review.dueAt) <= Date.now());
	const infra = $derived(workspace.typeById.get(entry.typeId)?.category !== 'doc');
	const choices = $derived([...new Set([30, 90, 180, 365, ...(entry.review.days ? [entry.review.days] : [])])].sort((a, b) => a - b));

	const loadConflicts = (id: string) => api.conflicts(id).then((c) => void (conflicts = c), (e) => void (workspace.notice = errorText(e)));
	$effect(() => {
		if (infra) void loadConflicts(entry.id);
	});

	async function change(action: Promise<void>) {
		try {
			await action;
			await onchanged();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

{#if conflicts && (conflictCount(conflicts) || conflicts.hidden)}
	<section class={{ warn: conflictCount(conflicts) > 0 }}><h3>{m.conflicts()}</h3>{#key entry.id}<ConflictPanel {conflicts} entry={entry.id} onchanged={() => loadConflicts(entry.id)} />{/key}</section>
{/if}
{#if infra && (check || workspace.user?.admin)}
	<section>
		<div class="head">
			<h3>{m.check()}</h3>
			{#if workspace.user?.admin}
				<Menu label={m.options_for({ name: m.check() })}>
					{#snippet trigger()}<Icon name="more" />{/snippet}
					{#snippet children()}<li><button onclick={() => (configuring = true)}>{check ? m.edit() : m.check_setup()}</button></li>{/snippet}
				</Menu>
			{/if}
		</div>
		{#if check}<Reach {check} />{#if check.enabled && check.error === 'blocked' && workspace.user?.admin && check.config}<AllowHint addresses={[check.config.target]} />{/if}<CertNote {check} /><CheckHistory {check} />{:else}<span class="muted">{m.check_none()}</span>{/if}
	</section>
{/if}
<section class={{ warn: due }}>
	<div class="head">
		<h3>{m.review()}</h3>
		{#if entry.canEdit}
			<Menu label={m.options_for({ name: m.review() })}>
				{#snippet trigger()}<Icon name="more" />{/snippet}
				{#snippet children()}
					<li><button onclick={() => change(api.markReviewed(entry.id))}>{m.review_mark()}</button></li>
					<li class="line interval"><label for={uid}>{m.review_interval()}</label>
						<select id={uid} value={entry.review.days === undefined ? '' : String(entry.review.days)}
							onchange={(e) => change(api.setReviewDays(entry.id, e.currentTarget.value === '' ? undefined : Number(e.currentTarget.value)))}>
							<option value="">{entry.review.default ? m.review_default({ days: entry.review.default }) : m.review_default_off()}</option>
							{#each choices as d (d)}<option value={String(d)}>{m.review_days({ days: d })}</option>{/each}
							<option value="0">{m.review_never()}</option>
						</select></li>
				{/snippet}
			</Menu>
		{/if}
	</div>
	<p class={{ muted: !due }}>
		{#if due}{m.review_due()}{:else if entry.review.dueAt}{m.review_next({ when: formatMoment(entry.review.dueAt, getLocale()) })}{:else}{m.review_off()}{/if}
		{#if entry.review.at}{entry.review.by ? m.review_last_by({ when: formatRelative(entry.review.at, getLocale()), who: entry.review.by }) : m.review_last({ when: formatRelative(entry.review.at, getLocale()) })}{/if}
	</p>
	{#if due && entry.canEdit}<button class="now" onclick={() => change(api.markReviewed(entry.id))}>{m.review_mark()}</button>{/if}
</section>
{#if configuring}<CheckDialog {entry} onclose={() => (configuring = false)} />{/if}

<style>
	section { margin-top: 16px; }
	h3 { font-size: 13px; }
	.warn { padding: 8px 10px; border-radius: var(--radius); background: color-mix(in srgb, var(--warn) 10%, var(--bg)); box-shadow: inset 3px 0 var(--warn); }
	.head { display: flex; align-items: center; justify-content: space-between; }
	.interval { padding-inline: 10px; }
	.now { margin-top: 8px; }
</style>
