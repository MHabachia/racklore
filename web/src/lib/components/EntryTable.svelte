<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { ListedEntry, ViewConfig } from '#lib/api/client.ts';
	import type { Column } from '#lib/columns.ts';
	import { formatRelative } from '#lib/format.ts';
	import { columnLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import FieldValue from './FieldValue.svelte';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	import QuickEdit, { type QuickField } from './QuickEdit.svelte';

	interface Props {
		items: ListedEntry[];
		config: ViewConfig;
		columns: Column[];
		onsort?: (by: string) => void;
		/** Gesetzt, sobald sich Einträge auswählen und direkt ändern lassen. */
		onchanged?: () => Promise<void>;
		selected?: ReadonlySet<string>;
	}
	let { items, config, columns, onsort, onchanged, selected = $bindable(new Set()) }: Props = $props();
	let quick = $state.raw<{ entry: ListedEntry; field: QuickField; anchor: HTMLElement } | null>(null);
	let last = -1; // zuletzt angeklickte Zeile, für eine Auswahl mit Umschalt

	const editable = $derived(items.filter((e) => e.canEdit));
	const every = $derived(editable.length > 0 && editable.every((e) => selected.has(e.id)));
	function toggle(event: MouseEvent, index: number) {
		const on = (event.currentTarget as HTMLInputElement).checked;
		const from = event.shiftKey && last >= 0 ? Math.min(last, index) : index;
		const next = new Set(selected);
		for (const e of items.slice(from, (event.shiftKey && last >= 0 ? Math.max(last, index) : index) + 1)) {
			if (!e.canEdit) continue;
			if (on) next.add(e.id);
			else next.delete(e.id);
		}
		last = index;
		selected = next;
	}

	const type = $derived(workspace.typeById.get(config.filter.type));
	const sortable = (c: Column) => !['ports', 'folder', 'tags'].includes(c.key);
	const blank = (e: ListedEntry, c: Column) =>
		c.field ? !e.fields[c.key]
		: c.key === 'folder' ? !e.parentId
		: c.key === 'status' ? !e.status
		: c.key === 'interfaces' ? !e.addresses.length
		: c.key === 'ports' ? !e.ports.length
		: c.key === 'tags' && !e.tags.length;
	/** Leere, aber änderbare Zellen bleiben auf dem Handy stehen, sonst ließe sich dort nichts eintragen. */
	const quickly = (e: ListedEntry, c: Column) =>
		!!onchanged && e.canEdit && (c.key === 'status' || c.key === 'tags' || c.key === 'interfaces' && !!workspace.typeById.get(e.typeId)?.fields.some((f) => f.kind === 'interfaces'));
</script>

{#snippet head(key: string, label: string)}
	<th scope="col" aria-sort={config.sort === key ? (config.desc ? 'descending' : 'ascending') : undefined}>
		{#if onsort}<button onclick={() => onsort(key)}>{label}{#if config.sort === key}<Icon name={config.desc ? 'down' : 'up'} size={12} />{/if}</button>{:else}{label}{/if}
	</th>
{/snippet}

{#snippet cell(e: ListedEntry, field: QuickField, label: string, content: Snippet)}
	{#if onchanged && e.canEdit}<button class="quiet edit" title={label} onclick={(ev) => (quick = { entry: e, field, anchor: ev.currentTarget })}>{@render content()}<span class="visually-hidden">, {label}</span></button>{:else}{@render content()}{/if}
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_tabindex: sonst wäre die Tabelle per Tastatur nicht seitlich zu rollen -->
<div class="scroll" tabindex="0" role="region" aria-label={m.display_table()}>
	<table>
		<thead>
			<tr>
				{#if onchanged}<th class="pick" scope="col" data-label={m.select_all()}><input type="checkbox" aria-label={m.select_all()} title={m.select_all()} checked={every} indeterminate={!every && selected.size > 0} disabled={!editable.length} onchange={() => (selected = new Set(every ? [] : editable.map((e) => e.id)))} /></th>{/if}
				{@render head('title', m.title())}
				{#each columns as c (c.key)}{#if sortable(c)}{@render head(c.key, columnLabel(type, c))}{:else}<th scope="col">{columnLabel(type, c)}</th>{/if}{/each}
			</tr>
		</thead>
		<tbody>
			{#each items as e, i (e.id)}
				{const own = $derived(workspace.typeById.get(e.typeId))}
				<tr class={{ chosen: selected.has(e.id) }}>
					{#if onchanged}<td class="pick">{#if e.canEdit}<input type="checkbox" aria-label={m.select_one({ title: e.title })} checked={selected.has(e.id)} onclick={(ev) => toggle(ev, i)} />{/if}</td>{/if}
					<th scope="row"><a href={nodeHref(e)}><TypeIcon name={workspace.icon(e)} tile />{e.title}</a></th>
					{#each columns as c (c.key)}
						<!-- data-label beschriftet den Wert auf schmalen Bildschirmen, dort fehlen die Spaltenköpfe. -->
						<td data-label={columnLabel(type, c)} class={{ mono: c.key === 'interfaces' || c.key === 'ports', muted: c.key === 'updated', number: c.field?.kind === 'number' || c.field?.kind === 'size', blank: blank(e, c) && !quickly(e, c) }}>
							{#if c.field}<FieldValue type={type!} field={c.field} value={e.fields[c.key] ?? ''} />
							{:else if c.key === 'type'}{own ? typeName(own) : ''}
							{:else if c.key === 'status'}{#snippet status()}{#if e.status}<Led status={e.status} label="notable" />{:else}<span class="none">–</span>{/if}{/snippet}{@render cell(e, 'status', m.quick_status({ title: e.title }), status)}
							{:else if c.key === 'folder'}{workspace.byId.get(e.parentId)?.title ?? ''}
							{:else if c.key === 'interfaces'}{#snippet ips()}{#if e.addresses.length}{e.addresses.join(', ')}{:else}<span class="none">–</span>{/if}{/snippet}{#if own?.fields.some((f) => f.kind === 'interfaces')}{@render cell(e, 'addresses', m.quick_addresses({ title: e.title }), ips)}{/if}
							{:else if c.key === 'ports'}{e.ports.join(', ')}
							{:else if c.key === 'tags'}{#snippet tags()}{#each e.tags as t (t)}<span class="tag">{t}</span>{:else}<span class="none">–</span>{/each}{/snippet}{@render cell(e, 'tags', m.quick_tags({ title: e.title }), tags)}
							{:else if c.key === 'updated'}<time datetime={e.updatedAt}>{formatRelative(e.updatedAt, getLocale())}</time>{/if}
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
</div>
{#if quick && onchanged}{#key quick}<QuickEdit id={quick.entry.id} title={quick.entry.title} status={quick.entry.status} field={quick.field} anchor={quick.anchor} onclose={() => (quick = null)} onsaved={onchanged} />{/key}{/if}

<style>
	.scroll { overflow-x: auto; }
	table { width: 100%; border-collapse: collapse; }
	th, td { max-width: 320px; height: 40px; padding: 0 12px 0 0; border-bottom: 1px solid var(--line); overflow: hidden; text-align: left; text-overflow: ellipsis; white-space: nowrap; }
	thead th { color: var(--muted); font-size: 12.5px; font-weight: 500; }
	thead button { min-height: 28px; padding: 0; border: 0; background: none; color: inherit; font: inherit; }
	thead button:hover:not(:disabled) { background: none; color: var(--text); }
	tbody th { font-weight: 500; }
	tbody tr:hover { background: var(--panel); }
	th a { display: flex; align-items: center; gap: 8px; text-decoration: none; }
	th a:hover { text-decoration: underline; }
	.pick { width: 30px; }
	.pick input { display: block; }
	.chosen { background: color-mix(in srgb, var(--accent) 9%, transparent); }
	/* Der Knopf füllt die Zelle, ihr Text bleibt bündig mit der Spalte. */
	.edit { justify-content: flex-start; gap: 4px; max-width: 100%; min-height: 30px; margin-left: -7px; padding: 0 7px; overflow: hidden; font: inherit; }
	.none { color: var(--muted); }
	.number { font-variant-numeric: tabular-nums; }
	/* Auf dem Handy wird jede Zeile ein Block. Sortiert wird dort über das Menü neben den Filtern. */
	@media (width < 640px) {
		table, tbody { display: block; }
		thead tr { display: flex; align-items: center; }
		thead th:not(.pick) { display: none; }
		tbody tr { position: relative; display: grid; gap: 2px; padding: 8px 0; border-bottom: 1px solid var(--line); }
		tbody :is(th, td) { display: flex; align-items: center; max-width: none; height: auto; min-height: 30px; padding: 0; border: 0; white-space: normal; overflow-wrap: anywhere; }
		tbody td:not(.pick)::before { flex: 0 0 116px; color: var(--muted); font: 12.5px var(--sans); content: attr(data-label); }
		tbody td.blank { display: none; }
		tbody .pick + th { padding-left: 32px; }
		thead .pick { display: flex; align-items: center; gap: 14px; width: 100%; height: 36px; }
		thead .pick::after { content: attr(data-label); }
		tbody .pick { position: absolute; top: 8px; left: 0; }
	}
</style>
