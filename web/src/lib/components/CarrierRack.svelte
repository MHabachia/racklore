<script lang="ts">
	// Hosts als Einschübe, darin ihre Gäste. Wie im Schrank: links die Blende mit dem Namen, rechts der Inhalt.
	import { untrack } from 'svelte';
	import { api, type ListedEntry, type Relation, type TreeNode } from '#lib/api/client.ts';
	import { carriers } from '#lib/carriers.ts';
	import { errorText, statusLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Led from './Led.svelte';
	import Reach from './Reach.svelte';
	import TypeIcon from './TypeIcon.svelte';

	interface Props {
		entries: TreeNode[];
		troubled: (n: TreeNode) => boolean;
	}
	let { entries, troubled }: Props = $props();

	const UNITS = 6;
	const GUESTS = 12;
	let relations = $state.raw<Relation[] | null>(null);
	let addresses = $state.raw<ReadonlyMap<string, string>>(new Map());
	let all = $state(false);
	let error = $state('');

	async function load() {
		error = '';
		try {
			relations = (await api.graph({})).relations;
		} catch (e) {
			error = errorText(e);
		}
		// Adressen ergänzen das Bild nur. Fehlen sie, bleibt es brauchbar.
		const lists = await Promise.all(['host', 'vm', 'lxc'].map((type) => api.entries({ type, limit: 500 }).then((r) => r.items, () => [] as ListedEntry[])));
		addresses = new Map(lists.flat().flatMap((e) => (e.addresses[0] ? [[e.id, e.addresses[0]]] : [])));
	}
	$effect(() => {
		void workspace.restored;
		untrack(() => void load());
	});

	const units = $derived(relations ? carriers(entries, relations, troubled) : []);
	const shown = $derived(all ? units : units.filter((u, i) => i < UNITS || u.troubled));
	const idle = $derived.by(() => {
		const used = new Set(units.flatMap((u) => [u.node.id, ...u.guests.map((g) => g.node.id)]));
		return entries.filter((n) => n.typeId === 'host' && !used.has(n.id));
	});
</script>

{#snippet icon(n: TreeNode)}<TypeIcon name={workspace.icon(n)} tile />{/snippet}
{#snippet state(n: TreeNode)}
	{#if n.status && n.status !== 'active'}<Led status={n.status} label />{:else}<Led status={n.status} />{/if}
	{#if workspace.checks.get(n.id)}<Reach check={workspace.checks.get(n.id)!} short />{/if}
{/snippet}

{#if error}<p class="alert" role="alert">{error} <button onclick={load}>{m.retry()}</button></p>
{:else if !relations}<p class="muted" role="status">{m.loading()} …</p>
{:else if !units.length}<p class="card muted">{m.racks_empty()}</p>
{:else}
	<ul class="units">
		{#each shown as u (u.node.id)}
			<li class={['unit', { bad: troubled(u.node) }]}>
				<a class="face" href={nodeHref(u.node)}>{@render icon(u.node)}<span class="name"><strong>{u.node.title}</strong>{#if addresses.get(u.node.id)}<small class="mono">{addresses.get(u.node.id)}</small>{/if}</span><span class="state">{@render state(u.node)}</span></a>
				<ul class="bays">
					{#each u.guests.slice(0, GUESTS) as g (g.node.id)}
						<li class={['bay', { bad: troubled(g.node) }]}>
							<a href={nodeHref(g.node)}>{@render icon(g.node)}<span class="name"><strong>{g.node.title}</strong>{#if addresses.get(g.node.id)}<small class="mono">{addresses.get(g.node.id)}</small>{/if}</span><span class="state">{@render state(g.node)}</span></a>
							{#if g.inner.length}
								<ul class="chips">
									{#each g.inner.slice(0, GUESTS) as n (n.id)}
										<li><a class={['chip', { notable: troubled(n) }]} href={nodeHref(n)} title={n.status ? `${n.title}: ${statusLabel(n.status)}` : n.title}><Led status={n.status} />{n.title}{#if troubled(n) && n.status !== 'active'}<span class="muted">{statusLabel(n.status)}</span>{/if}{#if workspace.checks.get(n.id)}<Reach check={workspace.checks.get(n.id)!} short />{/if}</a></li>
									{/each}
									{#if g.inner.length > GUESTS}<li><a class="chip muted" href="/map?root={g.node.id}">{m.racks_guests_more({ count: g.inner.length - GUESTS })}</a></li>{/if}
								</ul>
							{/if}
						</li>
					{/each}
					{#if u.guests.length > GUESTS}<li class="bay rest"><a class="muted" href="/map?root={u.node.id}">{m.racks_guests_more({ count: u.guests.length - GUESTS })}</a></li>{/if}
				</ul>
			</li>
		{/each}
	</ul>
	{#if shown.length < units.length}<p class="after"><button onclick={() => (all = true)}>{m.racks_more({ count: units.length - shown.length })}</button></p>{/if}
	{#if idle.length}
		<p class="after muted idle">{m.racks_idle()} {#each idle.slice(0, GUESTS) as n (n.id)}<a class="chip" href={nodeHref(n)}>{@render state(n)}{n.title}</a>{/each}{#if idle.length > GUESTS}<a class="chip" href="/views?as=table&type=host">{m.racks_guests_more({ count: idle.length - GUESTS })}</a>{/if}</p>
	{/if}
{/if}

<style>
	.units { display: grid; gap: 8px; }
	.unit { display: grid; grid-template-columns: 176px minmax(0, 1fr); overflow: hidden; border-radius: 10px; background: var(--panel); }
	:global(:root[data-theme='light']) .unit { box-shadow: 0 0 0 1px var(--line); }
	a { color: inherit; text-decoration: none; }
	.face, .bay > a { display: flex; align-items: center; gap: 10px; min-width: 0; }
	.face { padding: 12px 14px; background: color-mix(in srgb, var(--raised) 70%, var(--panel)); }
	.unit.bad .face { box-shadow: inset 3px 0 var(--bad); }
	a:hover strong { text-decoration: underline; }
	.name { display: grid; min-width: 0; }
	.face .name { flex: 1; }
	strong { overflow: hidden; font-weight: 550; text-overflow: ellipsis; white-space: nowrap; }
	small { color: var(--muted); font-size: 12px; }
	.state { display: inline-flex; flex: none; flex-wrap: wrap; gap: 4px 6px; font-size: 12.5px; }
	.bays { display: flex; flex-wrap: wrap; gap: 8px; padding: 10px; }
	.bay { display: grid; align-content: start; gap: 8px; max-width: 100%; padding: 8px 10px; border-radius: 7px; background: var(--bg); }
	.bay.bad { box-shadow: inset 0 0 0 1.5px var(--bad); }
	.rest { align-content: center; }
	.chips { display: flex; flex-wrap: wrap; gap: 5px; }
	.chip { display: inline-flex; align-items: center; gap: 6px; min-height: 24px; padding: 1px 8px; border-radius: 6px; background: var(--panel); font-size: 12.5px; }
	.chip:hover { background: var(--raised); }
	.chip.notable { background: color-mix(in srgb, var(--warn) 12%, var(--panel)); }
	.after { margin-top: 10px; }
	.idle { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 13px; }
	.idle .chip { color: var(--text); }
	@container main (width < 640px) { .unit { grid-template-columns: minmax(0, 1fr); } }
</style>
