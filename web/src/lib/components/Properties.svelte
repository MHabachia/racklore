<script lang="ts">
	import type { Entry, EntryType, Field } from '#lib/api/client.ts';
	import { fieldLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import CopyButton from './CopyButton.svelte';
	import FieldValue from './FieldValue.svelte';
	import Icon from './Icon.svelte';
	import type { QuickField } from './QuickEdit.svelte';

	let { entry, type, onedit }: { entry: Entry; type: EntryType; onedit?: (field: QuickField, anchor: HTMLElement) => void } = $props();

	const has = (f: Field) =>
		f.kind === 'interfaces' ? entry.interfaces.length > 0 : f.kind === 'ports' ? entry.ports.length > 0 : !!entry.fields[f.key];
	const shown = $derived(type.fields.filter(has));
</script>

{#if entry.tags.length || onedit}
	<div class="tags">
		{#if entry.tags.length}<ul aria-label={m.tags()}>{#each entry.tags as tag (tag)}<li><a class="tag" href="/search?tag={encodeURIComponent(tag)}">{tag}</a></li>{/each}</ul>{/if}
		{#if onedit}<button class="quiet small" onclick={(e) => onedit('tags', e.currentTarget)} aria-label={entry.tags.length ? m.quick_tags({ title: entry.title }) : undefined}><Icon name={entry.tags.length ? 'pen' : 'plus'} size={13} />{#if !entry.tags.length}{m.tags_add()}{/if}</button>{/if}
	</div>
{/if}
{#if shown.length === 0 && !entry.tags.length}
	<p class="muted">{m.no_properties()}</p>
{:else}
	<dl>
		{#each shown as f (f.id)}
			{const value = $derived(entry.fields[f.key] ?? '')}
			<div class={{ wide: f.kind === 'interfaces' || f.kind === 'ports' }}>
				<dt>{fieldLabel(type, f)}{#if f.kind === 'interfaces' && onedit}<button class="quiet small" onclick={(e) => onedit('addresses', e.currentTarget)} aria-label={m.quick_addresses({ title: entry.title })}><Icon name="pen" size={13} /></button>{/if}</dt>
				<dd>
					{#if f.kind === 'interfaces'}
						{#each entry.interfaces as nic, i (i)}
							<div class="nic">
								{#if nic.name}<span class="mono muted">{nic.name}</span>{/if}
								{#each nic.addresses as ip (ip)}<span class="mono strong ip">{ip}<CopyButton value={ip} /></span>{/each}
								{#if nic.mac}<span class="mono muted">{nic.mac}</span>{/if}
							</div>
						{/each}
					{:else if f.kind === 'ports'}
						<ul class="ports">
							{#each entry.ports as p, i (i)}
								<li class="mono">
									{#if p.hostPort}{p.bindIp ? (p.bindIp.includes(':') ? `[${p.bindIp}]:` : `${p.bindIp}:`) : ''}{p.hostPort}{p.hostPort === p.targetPort ? '' : `:${p.targetPort}`}{:else}<span class="muted">{p.targetPort}</span>{/if}<span class="muted">/{p.proto}</span>
								</li>
							{/each}
						</ul>
					{:else if f.kind === 'url'}<span class="url"><FieldValue {type} field={f} {value} /><CopyButton {value} /></span>
					{:else}<FieldValue {type} field={f} {value} />{/if}
				</dd>
			</div>
		{/each}
	</dl>
{/if}

<style>
	.tags { display: flex; align-items: center; gap: 4px; margin-bottom: 8px; }
	.tags ul { display: flex; flex-wrap: wrap; gap: 4px; }
	.small { min-height: 26px; padding: 0 7px; color: var(--muted); font-size: 12.5px; font-weight: 450; }
	.url { display: grid; grid-template-columns: minmax(0, auto) auto; justify-content: start; align-items: center; gap: 2px; }
	.url > :global(:first-child) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ip { display: inline-flex; align-items: center; gap: 2px; }
	dl > div { display: grid; grid-template-columns: 104px 1fr; gap: 8px; padding: 6px 0; border-bottom: 1px solid var(--line); }
	dl > .wide { grid-template-columns: 1fr; gap: 3px; }
	dt { color: var(--muted); font-size: 12.5px; }
	dd { min-width: 0; overflow-wrap: anywhere; }
	.nic { display: flex; flex-wrap: wrap; gap: 0 12px; padding: 2px 0; }
	.strong { font-weight: 500; }
	.ports { display: flex; flex-wrap: wrap; gap: 4px; }
	.ports li { padding: 1px 6px; border: 1px solid var(--line); border-radius: var(--radius); }
</style>
