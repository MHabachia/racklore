<script lang="ts">
	import { api, type EntryCable } from '#lib/api/client.ts';
	import { seenFrom } from '#lib/cable.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { undoCable } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import CableDialog from './CableDialog.svelte';
	import CableFacts from './CableFacts.svelte';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import TypeIcon from './TypeIcon.svelte';

	/** onselect: Im Netzplan wählt ein Klick das Gerät aus, statt die Seite zu wechseln. */
	let { id, onchanged, onselect, count = $bindable(0) }: { id: string; onchanged?: () => unknown; onselect?: (id: string) => void; count?: number } = $props();
	let cables = $state.raw<EntryCable[] | null>(null);
	let failed = $state(false);
	let dialog = $state.raw<{ cable?: EntryCable } | null>(null);
	const title = $derived(workspace.byId.get(id)?.title ?? '');
	const order = new Intl.Collator(undefined, { numeric: true });

	async function load() {
		const mine = id;
		try {
			const list = await api.cables(mine);
			if (mine !== id) return;
			cables = list.toSorted((a, b) => order.compare(seenFrom(a, id).own.port, seenFrom(b, id).own.port) || order.compare(a.peer.title, b.peer.title));
			count = cables.length;
			failed = false;
		} catch (e) {
			console.error(e);
			failed = true;
		}
	}
	$effect(() => {
		void [id, workspace.restored];
		void load();
	});
	async function changed() {
		await load();
		await onchanged?.();
	}
	async function remove(c: EntryCable) {
		try {
			await api.removeCable(c.id);
			workspace.offerUndo(m.cable_removed(), [undoCable(api, c, `${title} – ${c.peer.title}`)]);
			await changed();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

<section class={{ wide: !onselect }}>
	<div class="head">
		<h2>{m.cables()}</h2>
		{#if workspace.nodes.some((n) => n.kind === 'entry' && n.canEdit)}
			{#if onselect}<button class="icon" onclick={() => (dialog = {})} aria-label={m.cable_add()} title={m.cable_add()}><Icon name="plus" /></button>
			{:else}<button onclick={() => (dialog = {})}><Icon name="plus" />{m.cable_add()}</button>{/if}
		{/if}
	</div>
	{#if failed}<p class="muted">{m.cables_failed()}</p>
	{:else if cables?.length === 0}<p class="muted">{m.cables_none()}</p>
	{:else if cables}
		<ul>
			{#each cables as c (c.id)}
				{const ends = $derived(seenFrom(c, id))}
				<li>
					<span class={['port', { muted: !ends.own.port }]}>{ends.own.port || m.cable_port_unknown()}</span>
					<span class="far">
						{#snippet label()}<TypeIcon name={workspace.icon(c.peer)} /><span>{c.peer.title}</span>{/snippet}
						<span class="line">
							{#if onselect}<button class="target" onclick={() => onselect(c.peer.id)}>{@render label()}</button>
							{:else}<a class="target" href={nodeHref(c.peer)}>{@render label()}</a>{/if}
							<span class={{ muted: !ends.peer.port }}>{ends.peer.port ? m.cable_port({ port: ends.peer.port }) : m.cable_port_unknown()}</span>
						</span>
						<CableFacts cable={c} />
					</span>
					<Menu label={m.cable_options({ title: c.peer.title })}>
						{#snippet trigger()}<Icon name="more" />{/snippet}
						{#snippet children()}
							<li><a href="/map/plan?cable={c.id}"><Icon name="incident" />{m.cable_impact()}</a></li>
							{#if c.canEdit}
								<li><button onclick={() => (dialog = { cable: c })}><Icon name="pen" />{m.edit()}</button></li>
								<li class="line"><button class="bad" onclick={() => remove(c)}><Icon name="trash" />{m.delete()}</button></li>
							{/if}
						{/snippet}
					</Menu>
				</li>
			{/each}
		</ul>
	{/if}
</section>
{#if dialog}<CableDialog from={id} cable={dialog.cable} onclose={() => (dialog = null)} onchanged={changed} />{/if}

<style>
	section { margin-top: 22px; }
	.head { display: flex; align-items: center; gap: 8px; min-height: 34px; }
	.head h2 { flex: 1; }
	section > p { margin-top: 6px; }
	section > ul > li { display: grid; grid-template-columns: minmax(44px, 110px) minmax(0, 1fr) auto; align-items: center; gap: 12px; padding: 6px 0; border-bottom: 1px solid var(--line); }
	section:not(.wide) > ul > li { grid-template-columns: minmax(0, 1fr) auto; }
	section:not(.wide) .port { grid-column: 1; margin-bottom: -8px; font-size: 12.5px; }
	section:not(.wide) .far { grid-column: 1; }
	section:not(.wide) li > :global(details) { grid-column: 2; grid-row: 1 / span 2; }
	.port { font-weight: 600; overflow-wrap: anywhere; }
	.port.muted { font-weight: 400; }
	.far { min-width: 0; }
	.line { display: flex; flex-wrap: wrap; align-items: center; gap: 0 12px; }
	.target { display: inline-flex; align-items: center; justify-content: flex-start; gap: 8px; min-height: 26px; padding: 0; border: 0; background: none; font-size: 14px; font-weight: 500; text-align: left; text-decoration: none; white-space: normal; overflow-wrap: anywhere; }
	.target:hover { text-decoration: underline; }
</style>
