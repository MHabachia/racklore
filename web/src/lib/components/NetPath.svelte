<script lang="ts">
	import { api, type NetPath } from '#lib/api/client.ts';
	import { seenFrom } from '#lib/cable.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import TypeIcon from './TypeIcon.svelte';

	/** onloaded meldet die Stationen, damit der Plan sie hervorheben kann. version lädt neu, etwa nach einem neuen Kabel. */
	let { id, version = 0, onloaded }: { id: string; version?: number; onloaded?: (ids: string[]) => void } = $props();
	let path = $state.raw<NetPath | null>(null);
	let error = $state('');

	$effect(() => {
		void [version, workspace.restored];
		const mine = id;
		api.path(mine).then(
			(p) => {
				if (mine !== id) return;
				path = p;
				error = '';
				onloaded?.(p.hops.map((h) => h.entry.id));
			},
			(e) => { if (mine === id) error = errorText(e); }
		);
	});
	const reasons = { no_internet: m.path_none_no_internet, no_cable: m.path_none_no_cable, no_way: m.path_none_no_way };
</script>

<section>
	<h2>{m.path_title()}</h2>
	{#if error}<p class="muted">{error}</p>
	{:else if !path}<p class="muted" role="status">{m.loading()} …</p>
	{:else if path.reason}
		<p class="muted">{reasons[path.reason]()}</p>
		{#if path.incomplete}<p class="muted">{m.path_incomplete()}</p>{/if}
	{:else}
		{#if path.uncertain}<p class="unsure">{m.path_uncertain()}</p>{/if}
		<ol>
			{#each path.hops as h, i (i)}
				{const ends = $derived(h.cable && seenFrom(h.cable, h.entry.id))}
				<li class={{ guess: h.guess }}>
					<a href={nodeHref(h.entry)}><TypeIcon name={workspace.icon(h.entry)} tile /><span>{h.entry.title}</span></a>
					{#if i}
						<small class="muted">
							{#if ends}
								{[ends.peer.port && path.hops[i - 1]!.entry.title && `${path.hops[i - 1]!.entry.title} ${m.cable_port({ port: ends.peer.port })}`, ends.own.port && `${h.entry.title} ${m.cable_port({ port: ends.own.port })}`].filter(Boolean).join(', ') || m.cable_port_unknown()}
							{:else if h.guess}{m.cable_port_unknown()}
							{:else}{m.path_runs_on()}{/if}
							{#if h.vlan}<span>{m.cable_vlan_untagged({ id: h.vlan })}</span>{/if}
							{#if h.guess}<span class="mark">{m.path_guess()}</span>{/if}
						</small>
					{/if}
					{#if h.router}<small class="muted">{m.path_routed({ title: h.router.title })}</small>{/if}
				</li>
			{/each}
		</ol>
		<p class="muted note">{m.path_note()}</p>
	{/if}
</section>

<style>
	section { margin-top: 22px; }
	h2 { margin-bottom: 8px; }
	ol { margin: 0; padding: 0; list-style: none; }
	li { position: relative; padding: 0 0 14px; }
	/* Die Leitung zwischen zwei Stationen, gestrichelt wenn nur vermutet. */
	li:not(:last-child)::before { content: ''; position: absolute; top: 28px; bottom: 2px; left: 12px; border-left: 2px solid var(--control); }
	li:has(+ .guess)::before { border-left-style: dashed; }
	a { display: inline-flex; align-items: center; gap: 10px; font-weight: 500; text-decoration: none; overflow-wrap: anywhere; }
	a:hover span { text-decoration: underline; }
	small { display: flex; flex-wrap: wrap; gap: 0 10px; margin-left: 36px; font-size: 12.5px; overflow-wrap: anywhere; }
	.mark, .unsure { color: var(--warn); }
	.unsure { margin-bottom: 10px; }
	.note { font-size: 12.5px; }
</style>
