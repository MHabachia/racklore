<script lang="ts">
	// Verlauf eines Status-Checks: Verfügbarkeit, Balken je Tag, Antwortzeit und Ausfälle.
	import { api, type Check, type CheckHistory } from '#lib/api/client.ts';
	import { formatMoment } from '#lib/format.ts';
	import { days, formatDuration, formatShare, latencyPaths } from '#lib/history.ts';
	import { checkError, errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	const DAYS = 90;
	const WEEK = 7 * 86_400_000;
	const FEW = 5;
	let { check }: { check: Check } = $props();
	let history = $state.raw<CheckHistory | null>(null);
	let error = $state('');
	let request = 0;

	async function load(id: string) {
		const mine = ++request;
		try {
			const h = await api.checkHistory(id);
			if (mine === request) [history, error] = [h, ''];
		} catch (e) {
			if (mine === request) error = errorText(e);
		}
	}
	const version = $derived(`${check.entryId} ${check.checkedAt ?? ''} ${check.since}`);
	$effect(() => {
		void version;
		void load(check.entryId);
	});

	const locale = getLocale();
	const share = (x: number | null | undefined) => (x == null ? '–' : formatShare(x, locale));
	const dayName = (d: Date) => new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(d);
	const list = $derived(history ? days(history.hours, DAYS) : []);
	const measured = $derived(list.filter((d) => d.uptime !== null));
	const spans = $derived(history ? ([[m.uptime_day(), history.uptime.day], [m.uptime_days({ count: 7 }), history.uptime.week], [m.uptime_days({ count: 30 }), history.uptime.month], [m.uptime_days({ count: DAYS }), history.uptime.quarter]] as const) : []);
	const line = $derived.by(() => {
		const to = Date.now();
		return latencyPaths(history?.hours ?? [], to - WEEK, to, 270, 36);
	});
	const level = (x: number | null) => (x === null ? 'none' : x >= 1 ? 'ok' : x >= 0.95 ? 'warn' : 'bad');
	const label = (d: { start: Date; uptime: number | null }) => `${dayName(d.start)}: ${d.uptime === null ? m.uptime_none() : share(d.uptime)}`;
</script>

{#if error}<p class="muted" role="alert">{error}</p>
{:else if history && measured.length}
	<dl>{#each spans as [name, value] (name)}<div><dt>{name}</dt><dd>{share(value)}</dd></div>{/each}</dl>
	<svg viewBox="0 0 270 28" role="img" aria-label={m.uptime_chart({ days: DAYS, share: share(history.uptime.quarter) })}>
		<!-- Schlechte Tage sind auch an der Höhe zu erkennen, nicht nur an der Farbe. -->
		{#each list as d, i (i)}{const height = $derived(d.uptime === null ? 4 : d.uptime >= 1 ? 28 : 8 + 14 * d.uptime)}<rect class={level(d.uptime)} x={i * 3} y={28 - height} width="2" {height}><title>{label(d)}</title></rect>{/each}
	</svg>
	{#if line.paths.length}
		<figure>
			<figcaption>{m.latency_week({ max: line.max })}</figcaption>
			<svg viewBox="0 -2 270 40" aria-hidden="true"><path class="base" d="M0 36H270" /><path class="line" d={line.paths.join('')} /></svg>
		</figure>
	{/if}
	{#if history.outages.length}
		<h4>{m.check_outages()}</h4>
		<ul>
			{#each history.outages.slice(0, FEW) as o (o.began)}
				<li><time datetime={o.began}>{formatMoment(o.began, locale)}</time>
					<span class="muted">{o.ended ? formatDuration(Date.parse(o.ended) - Date.parse(o.began), locale) : m.outage_open()} · {checkError(o.reason)}</span></li>
			{/each}
		</ul>
	{/if}
	<details>
		<summary>{m.uptime_table()}</summary>
		<table>
			<thead><tr><th scope="col">{m.uptime_date()}</th><th scope="col">{m.uptime()}</th><th scope="col">{m.latency()}</th></tr></thead>
			<tbody>{#each measured.toReversed() as d (d.start.getTime())}<tr><th scope="row">{dayName(d.start)}</th><td>{share(d.uptime)}</td><td>{d.latency === null ? '–' : `${Math.round(d.latency)} ms`}</td></tr>{/each}</tbody>
		</table>
	</details>
{:else if history}<p class="muted">{m.uptime_empty()}</p>
{/if}

<style>
	dl { display: grid; grid-template-columns: repeat(4, auto); justify-content: space-between; gap: 4px 10px; margin: 10px 0 8px; }
	dt { color: var(--muted); font-size: 12px; }
	dd { margin: 0; font-size: 13.5px; font-variant-numeric: tabular-nums; font-weight: 500; }
	svg { display: block; width: 100%; height: auto; }
	.ok { fill: var(--ok); }
	.warn { fill: var(--warn); }
	.bad { fill: var(--bad); }
	.none { fill: var(--line); }
	path { fill: none; vector-effect: non-scaling-stroke; }
	.line { stroke: var(--info); stroke-width: 1.5; stroke-linejoin: round; stroke-linecap: round; }
	.base { stroke: var(--line); }
	figure { margin: 12px 0 0; }
	figcaption, h4 { margin-bottom: 4px; color: var(--muted); font-size: 12px; font-weight: 500; }
	h4 { margin-top: 12px; }
	li { padding: 3px 0; font-size: 13px; }
	li > span { display: block; }
	details { margin-top: 10px; font-size: 13px; }
	summary { color: var(--muted); cursor: pointer; }
	table { width: 100%; margin-top: 6px; border-collapse: collapse; font-variant-numeric: tabular-nums; }
	th, td { padding: 3px 0; border-bottom: 1px solid var(--line); text-align: left; font-weight: 400; }
	thead th { color: var(--muted); font-size: 12px; }
</style>
