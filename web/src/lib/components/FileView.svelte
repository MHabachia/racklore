<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, ApiError, contentUrl, type FileDetail, type FileFolder, type FileInput } from '#lib/api/client.ts';
	import { folderPath } from '#lib/files.ts';
	import { formatFileSize, formatRelative } from '#lib/format.ts';
	import { errorText, fileCategoryLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { uploads } from '#lib/uploads.svelte.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import DropZone from './DropZone.svelte';
	import FileFolderSelect from './FileFolderSelect.svelte';
	import FileList, { fileIcon } from './FileList.svelte';
	import FilePreview from './FilePreview.svelte';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import NotFound from './NotFound.svelte';
	import TagInput from './TagInput.svelte';
	import TextField from './TextField.svelte';

	let { id }: { id: string } = $props();
	const uid = $props.id();

	let detail = $state.raw<FileDetail | null>(null);
	let folders = $state.raw<FileFolder[]>([]);
	let missing = $state(false);
	let error = $state('');
	let shown = $state(0); // angesehene Fassung, 0 ist die aktuelle
	let editing = $state<FileInput | null>(null);
	let deleting = $state(false);
	let busy = $state(false);

	const file = $derived(detail?.file);
	const home = $derived(file?.entryId ? workspace.byId.get(file.entryId) : undefined);
	const place = $derived([m.files(), ...folderPath(folders, file?.folderId ?? '').map((f) => f.title)].join(' / '));

	async function load() {
		try {
			detail = await api.file(id);
			error = '';
		} catch (e) {
			if (e instanceof ApiError && (e.status === 404 || e.status === 422)) missing = true;
			else error = errorText(e);
		}
	}
	onMount(async () => {
		await load();
		if (!detail) return;
		try {
			folders = (await api.fileFolders()).folders;
			// PDFs, die über die API kamen, werden beim ersten Ansehen durchsuchbar.
			if (detail.file.needsText) await (await import('#lib/pdf.ts')).indexText(detail.file);
		} catch (e) {
			console.error(e); // Vorschau und Eigenschaften funktionieren auch ohne
		}
	});

	async function addVersion(files: File[]) {
		const done = await uploads.add(files, { version: id });
		if (!done.length) return;
		shown = 0;
		await load();
	}

	async function restore(number: number) {
		if (busy) return;
		busy = true;
		try {
			await api.restoreFile(id, number);
			shown = 0;
			await load();
			workspace.notice = m.restored();
		} catch (e) {
			error = errorText(e);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{file?.name ?? m.loading()} – Racklore</title></svelte:head>

{#if missing}
	<NotFound />
{:else if !detail || !file}
	<div class="page">
		{#if error}<p class="alert" role="alert">{error}</p><p class="retry"><button onclick={load}>{m.retry()}</button></p>{:else}<p class="muted" role="status">{m.loading()} …</p>{/if}
	</div>
{:else}
	<div class="split">
		<article class="page">
			<DropZone enabled={file.canEdit} onfiles={addVersion} multiple={false}>
				{#snippet children(pick)}
					<div class="head">
						<h1><Icon name={fileIcon(file.category)} size={20} />{file.name}</h1>
						<div class="actions">
							<a class="button" href={contentUrl(id, shown, true)} download><Icon name="download" />{m.download()}</a>
							{#if file.canEdit}
								<button onclick={pick}><Icon name="upload" />{m.file_version_new()}</button>
								<button onclick={() => (editing = { name: file.name, folderId: file.folderId, entryId: file.entryId, tags: [...file.tags] })}>{m.edit()}</button>
								<button class="danger" onclick={() => (deleting = true)}>{m.delete()}</button>
							{/if}
						</div>
					</div>
					{#if error}<p class="alert" role="alert">{error}</p>{/if}
					{#if shown}
						<p class="shown" role="status"><span>{m.file_version_shown({ number: shown })}</span><button onclick={() => (shown = 0)}>{m.file_version_current()}</button></p>
					{/if}
					{#key [shown, file.version]}<FilePreview {file} version={shown} />{/key}
				{/snippet}
			</DropZone>
		</article>
		<aside aria-label={m.properties()}>
			<h2>{m.properties()}</h2>
			<dl>
				<dt>{m.file_category()}</dt><dd>{fileCategoryLabel(file.category)}</dd>
				<dt>{m.file_size()}</dt><dd>{formatFileSize(file.size, getLocale())}</dd>
				<dt>{m.file_mime()}</dt><dd class="mono">{file.mime}</dd>
				<dt>{m.file_changed()}</dt><dd>{formatRelative(file.updatedAt, getLocale())}{#if file.updatedBy}, {file.updatedBy}{/if}</dd>
				{#if home}<dt>{m.file_place_entry()}</dt><dd><a href={nodeHref(home)}>{home.title}</a></dd>
				{:else if !file.entryId && folders.length + Number(file.canEdit)}<dt>{m.file_place()}</dt><dd><a href={file.folderId ? `/files?folder=${file.folderId}` : '/files'}>{place}</a></dd>{/if}
				{#if file.tags.length}<dt>{m.tags()}</dt><dd class="tags">{#each file.tags as t (t)}<a href="/files?tag={encodeURIComponent(t)}">{t}</a>{/each}</dd>{/if}
				<dt>{m.file_hash()}</dt><dd class="mono hash">{file.sha256}</dd>
			</dl>

			<h2>{m.file_used_in()}</h2>
			<ul>
				{#each detail.usedIn as n (n)}
					{const node = $derived(workspace.byId.get(n))}
					{#if node}<li><a href={nodeHref(node)}><TypeIcon name={workspace.icon(node)} />{node.title}</a></li>{/if}
				{/each}
			</ul>
			{#if detail.hidden}<p class="muted">{m.file_used_hidden({ count: detail.hidden })}</p>
			{:else if !detail.usedIn.length}<p class="muted">{m.file_unused()}</p>{/if}

			{#if detail.duplicates.length}
				<h2>{m.file_duplicates()}</h2>
				<FileList files={detail.duplicates} compact />
			{/if}

			{#if detail.versions.length > 1}
				<h2>{m.file_versions()}</h2>
				<ol>
					{#each detail.versions as v (v.number)}
						{const current = $derived(v.number === file.version)}
						<li class="version">
							<span>{m.file_version({ number: v.number })}</span>
							<span class="muted">{[formatRelative(v.createdAt, getLocale()), v.userName, formatFileSize(v.size, getLocale())].filter(Boolean).join(', ')}</span>
							{#if !current}
								<span class="actions">
									<button class="quiet" aria-pressed={shown === v.number} onclick={() => (shown = v.number)}>{m.file_show()}</button>
									{#if file.canEdit}<button class="quiet" onclick={() => restore(v.number)} disabled={busy}>{m.file_restore()}</button>{/if}
								</span>
							{/if}
						</li>
					{/each}
				</ol>
			{/if}
		</aside>
	</div>

	{#if editing}
		{const f = $derived(editing)}
		<Dialog title={m.edit()} submit={m.save()} onclose={() => (editing = null)}
			onsubmit={async () => { await api.updateFile(id, $state.snapshot(f)); await load(); workspace.notice = m.saved(); }}>
			{#snippet children(errors)}
				<TextField label={m.name()} bind:value={f.name} error={errors.name} maxlength={200} autocomplete="off" />
				{#if f.entryId}
					<p><button type="button" onclick={() => (f.entryId = '')}>{m.file_place_move()}</button></p>
				{:else}
					<div><label for="{uid}-folder">{m.folder()}</label><FileFolderSelect id="{uid}-folder" {folders} bind:value={f.folderId} /></div>
				{/if}
				<TagInput bind:value={f.tags} />
			{/snippet}
		</Dialog>
	{/if}
	{#if deleting}
		<Dialog title={m.delete_title({ title: file.name })} submit={m.delete()} danger onclose={() => (deleting = false)}
			onsubmit={async () => { await api.removeFile(id); workspace.notice = m.deleted(); await goto(home ? nodeHref(home) : file.folderId ? `/files?folder=${file.folderId}` : '/files'); }}>
			{#snippet children()}<p>{m.file_delete_text()}</p>{/snippet}
		</Dialog>
	{/if}
{/if}

<style>
	.split { display: grid; grid-template-columns: minmax(0, 1fr) 300px; min-height: 100%; }
	.page { min-width: 0; padding: 16px 24px 40px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 16px; padding-bottom: 12px; border-bottom: 1px solid var(--line); }
	h1 { display: flex; align-items: center; gap: 10px; min-width: 0; font-size: 19px; overflow-wrap: anywhere; }
	h1 :global(svg) { color: var(--muted); }
	.alert { margin-bottom: 12px; }
	.retry { margin-top: 12px; }
	.shown { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin-bottom: 12px; padding: 6px 12px; border-radius: var(--radius); background: color-mix(in srgb, var(--warn) 10%, var(--bg)); box-shadow: inset 3px 0 var(--warn); }
	aside { min-width: 0; padding: 16px; border-left: 1px solid var(--line); background: var(--panel); }
	aside h2 { margin: 22px 0 6px; }
	aside h2:first-child { margin-top: 0; }
	dt { margin-top: 8px; color: var(--muted); font-size: 12.5px; }
	dd { overflow-wrap: anywhere; }
	.hash { font-size: 12px; }
	.tags { display: flex; flex-wrap: wrap; gap: 4px; }
	.tags a { padding: 1px 8px; border: 1px solid var(--line); border-radius: 10px; font-size: 12.5px; text-decoration: none; }
	ul a { display: flex; align-items: center; gap: 8px; min-height: var(--row); border-bottom: 1px solid var(--line); text-decoration: none; overflow-wrap: anywhere; }
	ul a:hover { background: var(--raised); }
	ol { margin: 0; padding: 0; list-style: none; }
	.version { display: grid; gap: 1px; padding: 6px 0; border-bottom: 1px solid var(--line); }
	.version .muted { font-size: 12.5px; }
	.version .actions button { padding: 0 6px; }
	[aria-pressed='true'] { background: var(--raised); }
	@media (width < 1000px) { .split { grid-template-columns: minmax(0, 1fr); } aside { border-left: 0; border-top: 1px solid var(--line); } }
	@media (width < 720px) { .page { padding-inline: 14px; } }
</style>
