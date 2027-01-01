<script lang="ts">
	import type { Conflicts, EntryRef } from '#lib/api/client.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref } from '#lib/workspace.svelte.ts';
	let { conflicts, self = '', label = '', onpick }: {
		conflicts: Conflicts;
		self?: string;
		/** Beschriftung der Schaltfläche je Konflikt, nur mit onpick. */
		label?: string;
		onpick?: (key: string) => void;
	} = $props();
	const unique = (list: EntryRef[]) => [...new Map(list.map((e) => [e.id, e])).values()].filter((e) => e.id !== self);
</script>

{#snippet entries(list: EntryRef[])}
	{#each unique(list) as e, i (e.id)}{#if i}{', '}{/if}<a href={nodeHref(e)}>{e.title}</a>{/each}
{/snippet}

{#snippet action(c: { key: string; canDismiss: boolean }, name: string)}
	{#if onpick && c.canDismiss}<button class="quiet" aria-label={`${label}: ${name}`} onclick={() => onpick(c.key)}>{label}</button>{/if}
{/snippet}

<ul>
	{#each conflicts.ips as c (c.key)}<li><span class="mono">{c.ip}</span><span>{self ? m.conflict_ip_also() : m.conflict_ip()} {@render entries(c.entries)}</span>{@render action(c, c.ip)}</li>{/each}
	{#each conflicts.ports as c (c.key)}
		<li><span class="mono">{c.port}/{c.proto}</span><span>{m.conflict_port({ carrier: c.carrier.title })} {@render entries(c.claims.map((x) => x.entry))}</span>{@render action(c, `${c.port}/${c.proto}`)}</li>
	{/each}
	{#each conflicts.reserved as c (c.key)}<li><span class="mono">{c.ip}</span><span>{self ? m.conflict_reserved_self({ purpose: c.purpose }) : m.conflict_reserved({ purpose: c.purpose })} {@render entries([c.entry])}</span>{@render action(c, c.ip)}</li>{/each}
	{#each conflicts.dhcp as c (c.key)}<li><span class="mono">{c.ip}</span><span>{self ? m.conflict_dhcp_self({ network: c.network.title }) : m.conflict_dhcp({ network: c.network.title })} {@render entries([c.entry])}</span>{@render action(c, c.ip)}</li>{/each}
	{#each conflicts.sockets as c (c.key)}
		<li><span class="mono">{c.port}</span><span>{self === c.entry.id ? m.conflict_socket_self() : m.conflict_socket()} {@render entries([c.entry])}{#if self !== c.entry.id}: {/if}{@render entries(c.peers)}</span>{@render action(c, c.port)}</li>
	{/each}
</ul>

<style>
	li { display: flex; flex-wrap: wrap; gap: 2px 14px; padding: 8px 0; }
	li + li { border-top: 1px solid var(--line); }
	.mono { min-width: 96px; font-weight: 500; }
	button { margin-left: auto; }
	a { color: var(--accent); overflow-wrap: anywhere; }
</style>
