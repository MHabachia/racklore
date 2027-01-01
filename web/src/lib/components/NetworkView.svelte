<script lang="ts">
	import { api, type Address, type Network, type Networks } from '#lib/api/client.ts';
	import { formatIPv4, nextFree, parseIPv4, parseRange, subnet } from '#lib/network.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { undoRelease } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import Led from './Led.svelte';
	import ReserveDialog from './ReserveDialog.svelte';

	/** Ohne onchanged ist die Ansicht nur zum Lesen, etwa auf der Übersicht. */
	let { data, onchanged }: { data: Networks; onchanged?: () => unknown } = $props();
	let reserving = $state.raw<{ network: Network; suggestion: string } | null>(null);

	async function release(n: Network, ip: string, purpose: string) {
		try {
			await api.release(n.entry.id, ip);
			workspace.offerUndo(m.release_done(), [undoRelease(api, n.entry.id, ip, purpose)]);
			await onchanged?.();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	function plan(n: Network) {
		const net = subnet(n.cidr);
		const byIp = new Map<number, Address[]>();
		for (const a of n.addresses) {
			const ip = parseIPv4(a.ip);
			if (ip !== null) byIp.set(ip, [...(byIp.get(ip) ?? []), a]);
		}
		const gateway = parseIPv4(n.gateway);
		const used = new Set(byIp.keys());
		if (gateway !== null) used.add(gateway);
		const reserved = new Map(n.reservations.flatMap((r) => { const ip = parseIPv4(r.ip); return ip === null ? [] : [[ip, r.purpose] as const]; }));
		for (const ip of reserved.keys()) used.add(ip);
		const dhcp = parseRange(n.dhcpRange);
		// Bei versteckten Einträgen wäre ein Vorschlag geraten.
		const free = net && !data.hidden ? nextFree(net, used, dhcp) : null;
		const cells =
			net && net.total <= 254
				? Array.from({ length: net.total }, (_, i) => {
						const ip = net.first + i;
						const owners = byIp.get(ip) ?? [];
						const kind = owners.some((o) => o.duplicate) ? 'duplicate' : owners.length ? 'used' : ip === gateway ? 'gateway' : reserved.has(ip) ? 'reserved' : dhcp && ip >= dhcp.from && ip <= dhcp.to ? 'dhcp' : '';
						return { ip: formatIPv4(ip), kind, owners: [...owners.map((o) => o.entry.title), ...(reserved.has(ip) ? [`${m.reservations()}: ${reserved.get(ip)}`] : [])].join(', ') };
					})
				: [];
		return { net, cells, free: free === null ? '' : formatIPv4(free), count: new Set(n.addresses.map((a) => a.ip)).size };
	}
</script>

{#snippet list(addresses: Address[])}
	<ul>
		{#each addresses as a, i (i)}
			<li class={{ duplicate: a.duplicate }}>
				<span class="mono">{a.ip}</span><a href={nodeHref(a.entry)}>{a.entry.title}</a><Led status={a.entry.status} />
				<span class="muted mono">{a.interface}</span>
				{#if a.duplicate}<strong>{m.network_duplicate()}</strong>{/if}
			</li>
		{/each}
	</ul>
{/snippet}

{#each data.networks as n (n.entry.id)}
	{const p = $derived(plan(n))}
	<section>
		<h2><Icon name="network" /><a href={nodeHref(n.entry)}>{n.entry.title}</a></h2>
		<p class="facts">
			{#if n.vlan}<span>{m.network_vlan({ id: n.vlan })}</span>{/if}
			{#if n.cidr}<span class="mono">{n.cidr}</span>{/if}
			{#if n.gateway}<span><span class="muted">{m.network_gateway()}</span> <span class="mono">{n.gateway}</span></span>{/if}
			{#if n.dhcpRange}<span><span class="muted">{m.network_dhcp()}</span> <span class="mono">{n.dhcpRange}</span></span>{/if}
			{#if n.cidr}<span>{p.net ? m.network_used({ used: p.count, total: p.net.total }) : m.network_used_large({ used: p.count })}</span>{/if}
			{#if p.free}<span><span class="muted">{m.network_next()}</span> <span class="mono">{p.free}</span></span>{/if}
		</p>
		{#if !n.cidr}<p class="muted">{m.network_no_cidr()}</p>
		{:else}
			{#if p.cells.length}
				<!-- Die Liste darunter enthält dieselben Angaben als Text. -->
				<div class="grid" role="img" aria-label={m.network_grid({ cidr: n.cidr })}>
					{#each p.cells as c (c.ip)}<span class={c.kind} title={c.owners ? `${c.ip} ${c.owners}` : c.ip}></span>{/each}
				</div>
			{/if}
			{#if n.reservations.length}
				<h3>{m.reservations()}</h3>
				<ul class="reserved">
					{#each n.reservations as r (r.ip)}
						<li><span class="mono">{r.ip}</span><span>{r.purpose}</span>{#if n.canEdit && onchanged}<button class="icon" onclick={() => release(n, r.ip, r.purpose)} aria-label={m.release({ ip: r.ip })}><Icon name="close" size={13} /></button>{/if}</li>
					{/each}
				</ul>
				<h3>{m.network_assigned()}</h3>
			{/if}
			{#if n.addresses.length}{@render list(n.addresses)}{:else}<p class="muted">{m.network_no_addresses()}</p>{/if}
		{/if}
			{#if n.cidr && n.canEdit && onchanged}<p class="act"><button onclick={() => (reserving = { network: n, suggestion: p.free })}><Icon name="plus" />{m.reserve()}</button></p>{/if}
	</section>
{/each}
{#if data.other.length}<section><h2>{m.network_other()}</h2>{@render list(data.other)}</section>{/if}
{#if data.hidden}<p class="muted">{m.network_hidden({ count: data.hidden })}</p>{/if}
{#if reserving}<ReserveDialog {...reserving} onclose={() => (reserving = null)} onchanged={() => onchanged?.()} />{/if}

<style>
	section { margin-bottom: 26px; }
	h2 { display: flex; align-items: center; gap: 8px; }
	h2 a { text-decoration: none; }
	.facts { display: flex; flex-wrap: wrap; gap: 2px 18px; margin: 4px 0 10px; }
	.grid { display: grid; grid-template-columns: repeat(auto-fill, 13px); gap: 3px; max-width: 520px; margin-bottom: 10px; }
	.grid span { height: 13px; border: 1px solid var(--line); border-radius: 2px; }
	.grid .used { border-color: var(--accent); background: var(--accent); }
	.grid .gateway { border: 2px solid var(--text); }
	.grid .reserved { border: 2px solid var(--accent); }
	.grid .dhcp { background: repeating-linear-gradient(45deg, var(--line) 0 2px, transparent 2px 5px); }
	.grid .duplicate { border-color: var(--bad); background: var(--bad); border-radius: 50%; }
	ul { max-width: 760px; border-top: 1px solid var(--line); }
	li { display: grid; grid-template-columns: minmax(120px, 190px) minmax(0, 1fr) 14px 90px auto; align-items: center; gap: 10px; min-height: 30px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	li a { text-decoration: none; font-weight: 500; }
	li a:hover { text-decoration: underline; }
	@container main (width < 640px) {
		li { grid-template-columns: auto minmax(0, 1fr) 14px; padding: 4px 0; }
		li .muted { display: none; }
		li strong { grid-column: 2; }
	}
	h3 { margin: 12px 0 4px; color: var(--muted); font-size: 12.5px; font-weight: 500; }
	.reserved li { grid-template-columns: minmax(120px, 190px) minmax(0, 1fr) auto; }
	.act { margin-top: 10px; }
	.duplicate strong { color: var(--bad); font-size: 12.5px; }
</style>
