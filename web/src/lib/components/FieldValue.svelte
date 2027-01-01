<script lang="ts">
	import type { EntryType, Field } from '#lib/api/client.ts';
	import { formatDate, formatSize } from '#lib/format.ts';
	import { optionLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	/** Einfacher Feldwert; Schnittstellen und Ports haben eigene Darstellungen. */
	let { type, field: f, value }: { type: EntryType; field: Field; value: string } = $props();
	const target = $derived(f.kind === 'ref' ? workspace.byId.get(value) : undefined);
	const isWeb = (url: string) => /^https?:\/\//i.test(url);
</script>

{#if value === ''}<!-- nichts anzugeben -->
{:else if f.kind === 'url' && isWeb(value)}
	<a class="mono" href={value} target="_blank" rel="noopener noreferrer" title={value}>{value.replace(/^https?:\/\//i, '').replace(/\/$/, '')}</a>
{:else if f.kind === 'ref'}
	{#if target}<a href={nodeHref(target)}>{target.title}</a>{:else}<span class="muted">{m.no_access()}</span>{/if}
{:else if f.kind === 'size'}{formatSize(Number(value), getLocale())}
{:else if f.kind === 'date'}{formatDate(value, getLocale())}
{:else if f.kind === 'bool'}{value === 'true' ? m.yes() : m.no()}
{:else if f.kind === 'select'}{optionLabel(type, value)}
{:else}<span class={{ mono: ['ip', 'cidr', 'url'].includes(f.kind) || ['path', 'image'].includes(f.key) }}>{value}</span>{/if}

<style>
	a { color: var(--accent); }
</style>
