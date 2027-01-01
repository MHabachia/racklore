<script lang="ts" module>
	const icons: Record<string, string> = { image: 'image', office: 'sheet', config: 'service', script: 'vm', log: 'note', archive: 'archive', media: 'media', diagram: 'network' };
	export const fileIcon = (category: string) => icons[category] ?? 'file';
</script>

<script lang="ts">
	import type { FileInfo } from '#lib/api/client.ts';
	import { formatFileSize, formatRelative } from '#lib/format.ts';
	import { fileCategoryLabel } from '#lib/messages.ts';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Icon from './Icon.svelte';
	let { files, compact = false }: { files: FileInfo[]; compact?: boolean } = $props();
</script>

<ul class={{ compact }}>
	{#each files as f (f.id)}
		<li>
			<a href="/files/{f.id}">
				<Icon name={fileIcon(f.category)} />
				<span class="name">{f.name}</span>
				{#if !compact}<span class="category">{fileCategoryLabel(f.category)}</span>{/if}
				<span class="size">{formatFileSize(f.size, getLocale())}</span>
				{#if !compact}<time datetime={f.updatedAt}>{formatRelative(f.updatedAt, getLocale())}</time>{/if}
			</a>
		</li>
	{/each}
</ul>

<style>
	ul { border-top: 1px solid var(--line); }
	li { border-bottom: 1px solid var(--line); }
	a { display: grid; grid-template-columns: 16px minmax(0, 1fr) 130px 90px 120px; align-items: center; gap: 10px; min-height: 34px; padding: 0 8px; text-decoration: none; }
	.compact a { grid-template-columns: 16px minmax(0, 1fr) auto; min-height: var(--row); padding: 0; }
	a:hover { background: var(--panel); }
	.compact a:hover { background: var(--raised); }
	a > :global(svg) { color: var(--muted); }
	.name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
	.compact .name { font-weight: 400; }
	.category, .size, time { color: var(--muted); font-size: 13px; }
	.size, time { text-align: right; }
	@container main (width < 640px) {
		a { grid-template-columns: 16px minmax(0, 1fr) auto; }
		.category, time { display: none; }
	}
</style>
