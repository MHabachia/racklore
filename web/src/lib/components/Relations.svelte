<script lang="ts">
	import type { Snippet } from 'svelte';
	import { api, type GraphData, type GraphNode, type Relation } from '#lib/api/client.ts';
	import { relationTypes } from '#lib/graph/graph.ts';
	import { errorText, relationInverse, relationLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { undoRelation } from '#lib/undo.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import RelationDialog from './RelationDialog.svelte';

	/** onselect: Auf der Karte wählt ein Klick den Eintrag aus, statt die Seite zu wechseln. */
	let { id, onchanged, onselect, count = $bindable(0), children }: { id: string; onchanged?: () => void; onselect?: (id: string) => void; count?: number; children?: Snippet } = $props();
	let data = $state.raw<GraphData | null>(null);
	let failed = $state(false);
	let adding = $state(false);

	async function load() {
		try {
			data = await api.graph({ root: id, depth: 1 });
			count = data.relations.filter((r) => r.sourceId === id || r.targetId === id).length;
			failed = false;
		} catch {
			failed = true;
		}
	}
	$effect(() => {
		void [id, workspace.restored];
		void load();
	});

	interface Line { relation: Relation; other: GraphNode }
	const groups = $derived.by(() => {
		const byId = new Map(data?.nodes.map((n) => [n.id, n]));
		const pick = (keep: (r: Relation) => boolean, other: (r: Relation) => string): Line[] =>
			(data?.relations ?? []).filter(keep).map((relation) => ({ relation, other: byId.get(other(relation))! }));
		return relationTypes
			.flatMap((t) =>
				t === 'connected_to'
					? [{ key: t, label: relationLabel(t), lines: pick((r) => r.type === t && (r.sourceId === id || r.targetId === id), (r) => (r.sourceId === id ? r.targetId : r.sourceId)) }]
					: [
							{ key: t, label: relationLabel(t), lines: pick((r) => r.type === t && r.sourceId === id, (r) => r.targetId) },
							{ key: `${t}<`, label: relationInverse(t), lines: pick((r) => r.type === t && r.targetId === id, (r) => r.sourceId) }
						]
			)
			.filter((g) => g.lines.length);
	});

	async function changed() {
		await load();
		onchanged?.();
	}
	async function remove(r: Relation, title: string) {
		try {
			await api.removeRelation(r.id);
			workspace.offerUndo(m.relation_removed(), [undoRelation(api, r, title)]);
			await changed();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

<section class={{ wide: !onselect }}>
	<div class="head">
		<h2>{m.relations()}</h2>
		{@render children?.()}
		<!-- Auch ohne Schreibrecht hier: Die Beziehung kann einem anderen, bearbeitbaren Eintrag gehören. -->
		{#if workspace.nodes.some((n) => n.kind === 'entry' && n.canEdit)}
			{#if onselect}<button class="icon" onclick={() => (adding = true)} aria-label={m.relation_add()} title={m.relation_add()}><Icon name="plus" /></button>
			{:else}<button onclick={() => (adding = true)}><Icon name="plus" />{m.relation_add()}</button>{/if}
		{/if}
	</div>
	{#if failed}<p class="muted">{m.relations_failed()}</p>
	{:else if data && !groups.length && !data.hidden}<p class="muted">{m.relations_none()}</p>{/if}
	<div class="groups">
	{#each groups as g (g.key)}
		<div class={{ card: !onselect }}>
		<h3>{g.label}</h3>
		<ul>
			{#each g.lines as { relation, other } (relation.id)}
				<li>
					{#snippet label()}<TypeIcon name={workspace.icon(other)} /><span>{other.title}{#if relation.auto}<small class="muted">{m.found_auto()}</small>{/if}{#if relation.note}<small class="muted">{relation.note}</small>{/if}</span>{/snippet}
					{#if onselect}<button class="target" onclick={() => onselect(other.id)}>{@render label()}</button>
					{:else}<a class="target" href={nodeHref(other)}>{@render label()}</a>{/if}
					{#if relation.canEdit}<button class="icon" onclick={() => remove(relation, other.title)} aria-label={m.relation_remove({ title: other.title })}><Icon name="close" size={13} /></button>{/if}
				</li>
			{/each}
		</ul>
		</div>
	{/each}
	</div>
	{#if data?.hidden}<p class="muted">{m.relations_hidden({ count: data.hidden })}</p>{/if}
</section>
{#if adding}<RelationDialog source={id} onclose={() => (adding = false)} oncreated={changed} />{/if}

<style>
	section:not(.wide) { margin-top: 22px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-height: 34px; }
	.head h2 { flex: 1 1 140px; }
	.wide .groups { display: grid; grid-template-columns: repeat(auto-fill, minmax(270px, 1fr)); gap: 14px; margin-top: 14px; }
	.wide .card { padding: 14px 16px; }
	.wide h3 { margin: 0 0 4px; }
	.wide li:last-child { border-bottom: 0; }
	h3 { margin: 8px 0 0; color: var(--muted); font-size: 12.5px; font-weight: 400; }
	li { display: flex; align-items: center; border-bottom: 1px solid var(--line); }
	.target { display: flex; flex: 1; align-items: center; justify-content: flex-start; gap: 8px; min-width: 0; min-height: var(--row); padding: 0; border: 0; background: none; font-size: 14px; font-weight: 400; text-align: left; text-decoration: none; white-space: normal; overflow-wrap: anywhere; }
	.target:hover { background: var(--raised); }
	.target :global(svg) { color: var(--muted); }
	small { display: block; font-size: 12.5px; }
	p { margin-top: 6px; }
</style>
