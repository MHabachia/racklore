<script lang="ts">
	import type { ListedEntry } from '#lib/api/client.ts';
	import { fieldLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import FieldValue from './FieldValue.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	let { items }: { items: ListedEntry[] } = $props();
</script>

<ul>
	{#each items as e (e.id)}
		{const type = $derived(workspace.typeById.get(e.typeId))}
		{const facts = $derived((type?.fields ?? []).filter((f) => f.kind !== 'interfaces' && f.kind !== 'ports' && e.fields[f.key]).slice(0, 3))}
		<li>
			<div class="head"><TypeIcon name={workspace.icon(e)} tile /><a href={nodeHref(e)}>{e.title}</a><Led status={e.status} /></div>
			<p class="muted">{type ? typeName(type) : ''}</p>
			{#if e.addresses.length}<p class="mono">{e.addresses.join(', ')}</p>{/if}
			{#if e.ports.length}<p class="mono" title={m.column_ports()}>{e.ports.join(', ')}</p>{/if}
			{#if facts.length}
				<dl>{#each facts as f (f.id)}<div><dt>{fieldLabel(type!, f)}</dt><dd><FieldValue type={type!} field={f} value={e.fields[f.key]!} /></dd></div>{/each}</dl>
			{/if}
			{#if e.tags.length}<p class="muted">{e.tags.join(', ')}</p>{/if}
		</li>
	{/each}
</ul>

<style>
	ul { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 10px; }
	li { display: grid; align-content: start; gap: 5px; min-width: 0; padding: 10px 12px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow-wrap: anywhere; }
	.head { display: flex; align-items: center; gap: 9px; }
	a { flex: 1; min-width: 0; font-weight: 600; text-decoration: none; }
	a:hover { text-decoration: underline; }
	p { display: flex; align-items: center; gap: 6px; }
	dl > div { display: grid; grid-template-columns: 90px minmax(0, 1fr); gap: 8px; }
	dt { color: var(--muted); font-size: 12.5px; }
</style>
