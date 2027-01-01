<script lang="ts">
	import type { Change } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';

	let { changes }: { changes: Change[] } = $props();
	const day = new Intl.DateTimeFormat(getLocale(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
	const time = new Intl.DateTimeFormat(getLocale(), { hour: '2-digit', minute: '2-digit' });
	const days = $derived.by(() => {
		const out: { label: string; changes: Change[] }[] = [];
		for (const c of changes) {
			const label = day.format(new Date(c.at));
			if (out.at(-1)?.label !== label) out.push({ label, changes: [] });
			out.at(-1)!.changes.push(c);
		}
		return out;
	});
</script>

{#each days as d (d.label)}
	<section>
		<h3>{d.label}</h3>
		<ol>
			{#each d.changes as c (`${c.entry.id}-${c.revision}`)}
				<li>
					<time class="muted" datetime={c.at}>{time.format(new Date(c.at))}</time>
					<TypeIcon name={workspace.icon(c.entry)} />
					<span><a href={nodeHref(c.entry)}>{c.entry.title}</a> <span class="muted">{c.revision === 1 ? m.timeline_created() : m.timeline_changed({ number: c.revision })}{#if c.userName}, {c.userName}{/if}</span></span>
				</li>
			{/each}
		</ol>
	</section>
{/each}

<style>
	section + section { margin-top: 18px; }
	h3 { margin-bottom: 4px; font-size: 13px; }
	ol { margin: 0; padding: 0; list-style: none; border-left: 2px solid var(--line); }
	li { display: grid; grid-template-columns: 52px 16px minmax(0, 1fr); align-items: center; gap: 8px; min-height: 30px; padding-left: 12px; overflow-wrap: anywhere; }
	li > :global(svg) { color: var(--muted); }
	time { font-variant-numeric: tabular-nums; }
	a { font-weight: 500; }
</style>
