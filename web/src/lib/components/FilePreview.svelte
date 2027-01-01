<script lang="ts">
	import { api, contentUrl, type FileInfo, type FilePreview } from '#lib/api/client.ts';
	import { formatFileSize } from '#lib/format.ts';
	import { highlight } from '#lib/highlight.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Prose from './Prose.svelte';

	/** version 0 steht für die aktuelle Fassung. */
	let { file, version }: { file: FileInfo; version: number } = $props();

	let data = $state.raw<FilePreview>();
	let error = $state('');
	let broken = $state(false);
	const url = $derived(contentUrl(file.id, version));
	// Ältere Fassungen können einen anderen Typ haben, den kennt erst die Antwort des Servers.
	const view = $derived(data?.view ?? file.view);
	const colored = $derived(data ? highlight(data.text, data.language) : null);

	$effect(() => {
		api.previewFile(file.id, version).then((p) => (data = p), (e: unknown) => (error = errorText(e)));
	});
</script>

{#if error}
	<p class="alert" role="alert">{error}</p>
{:else if !data}
	<p class="muted" role="status">{m.loading()} …</p>
{:else if broken}
	<p>{view === 'image' ? m.preview_failed() : m.preview_media()}</p>
{:else if view === 'image'}
	<div class="image"><img src={url} alt={file.name} onerror={() => (broken = true)} /></div>
{:else if view === 'audio'}
	<audio controls preload="metadata" src={url} onerror={() => (broken = true)}></audio>
{:else if view === 'video'}
	<!-- svelte-ignore a11y_media_has_caption (fremde Dateien, Untertitel sind nicht bekannt) -->
	<video controls preload="metadata" src={url} onerror={() => (broken = true)}></video>
{:else if view === 'pdf'}
	{#await import('./PdfView.svelte')}
		<p class="muted" role="status">{m.loading()} …</p>
	{:then { default: PdfView }}
		<PdfView file={file.id} {version} />
	{:catch}
		<p class="alert" role="alert">{m.preview_failed()}</p>
	{/await}
{:else if view === 'none'}
	<p>{m.preview_none()}</p>
{:else}
	{#if data.truncated}<p class="note">{m.preview_truncated()}</p>{/if}
	{#if view === 'markdown'}
		<Prose html={data.html} />
	{:else if view === 'table'}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollbarer Bereich) -->
		<div class="scroll" tabindex="0" role="region" aria-label={file.name}>
			<table>
				<thead><tr>{#each data.rows[0] ?? [] as cell, i (i)}<th scope="col">{cell}</th>{/each}</tr></thead>
				<tbody>{#each data.rows.slice(1) as row, r (r)}<tr>{#each row as cell, i (i)}<td>{cell}</td>{/each}</tr>{/each}</tbody>
			</table>
		</div>
	{:else if view === 'archive'}
		{#if !data.readable}<p class="note">{m.preview_unreadable()}</p>{/if}
		{#if data.entries.length}
			<p class="muted">{m.archive_count({ count: data.entries.length })}</p>
			<ul>
				{#each data.entries as e, i (i)}
					<li><span class="mono">{e.name}</span><span class="muted">{e.dir || e.size < 0 ? '' : formatFileSize(e.size, getLocale())}</span></li>
				{/each}
			</ul>
		{/if}
	{:else if !data.text}
		<p class="muted">{m.preview_empty()}</p>
	{:else}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollbarer Bereich) -->
		<pre tabindex="0"><code>{#if colored !== null}{@html colored}{:else}{data.text}{/if}</code></pre>
	{/if}
{/if}

<style>
	.note { margin-bottom: 10px; padding: 6px 12px; border-radius: var(--radius); background: var(--panel); box-shadow: inset 3px 0 var(--info); }
	/* Karomuster, damit durchsichtige Bilder auf jedem Grund zu erkennen sind. */
	.image { width: fit-content; max-width: 100%; border: 1px solid var(--line); background: repeating-conic-gradient(#d3d8dd 0 25%, #fff 0 50%) 0 0 / 16px 16px; }
	.image img { display: block; max-width: 100%; max-height: 80vh; }
	audio, video { width: 100%; max-width: 900px; max-height: 75vh; }
	pre { margin: 0; padding: 12px 14px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow-x: auto; line-height: 1.5; tab-size: 4; }
	.scroll { overflow-x: auto; }
	table { border-collapse: collapse; font-size: 13px; }
	th, td { padding: 4px 10px; border: 1px solid var(--line); text-align: left; white-space: nowrap; }
	th { background: var(--panel); }
	li { display: flex; justify-content: space-between; gap: 16px; padding: 4px 6px; border-bottom: 1px solid var(--line); }
	li .mono { overflow-wrap: anywhere; }
	li .muted { white-space: nowrap; }
</style>
