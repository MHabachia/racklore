<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type FileFolder, type FileInfo } from '#lib/api/client.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import DropZone from '#lib/components/DropZone.svelte';
	import FileFolderSelect from '#lib/components/FileFolderSelect.svelte';
	import FileList from '#lib/components/FileList.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { folderPath } from '#lib/files.ts';
	import { errorText, fileCategories, fileCategoryLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { pastedFiles } from '#lib/transfer.ts';
	import { uploads } from '#lib/uploads.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	const uid = $props.id();
	const params = $derived(page.url.searchParams);
	const folder = $derived(params.get('folder') ?? '');
	const category = $derived(params.get('category') ?? '');
	const tag = $derived(params.get('tag') ?? '');
	const name = $derived(params.get('name') ?? '');
	const filtered = $derived(!!(category || tag || name));

	let folders = $state.raw<FileFolder[]>([]);
	let canEdit = $state(false);
	let files = $state.raw<FileInfo[]>([]);
	let more = $state(false);
	let loading = $state(true);
	let error = $state('');
	let tags = $state.raw<string[]>([]);
	let editing = $state<{ id: string; parentId: string; title: string } | null>(null);
	let deleting = $state.raw<FileFolder | null>(null);

	const path = $derived(folderPath(folders, folder));
	const current = $derived(path.at(-1));
	const subfolders = $derived(folders.filter((f) => f.parentId === folder));

	async function loadFolders() {
		try {
			({ folders, canEdit } = await api.fileFolders());
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(async () => {
		await loadFolders();
		try {
			tags = await api.tags();
		} catch (e) {
			error = errorText(e);
		}
	});

	let request = 0;
	async function load(offset = 0) {
		const mine = ++request;
		loading = true;
		try {
			const r = await api.files(filtered ? { all: true, category, tag, name, offset } : { folder, offset });
			if (mine !== request) return;
			files = offset ? [...files, ...r.files] : r.files;
			more = r.more;
			error = '';
		} catch (e) {
			if (mine === request) error = errorText(e);
		} finally {
			if (mine === request) loading = false;
		}
	}
	$effect(() => {
		void uploads.finished;
		void load();
	});

	function set(key: string, value: string) {
		const next = new URLSearchParams(params.toString());
		if (value) next.set(key, value);
		else next.delete(key);
		void goto(`/files?${next}`, { replace: true, reset: false });
	}
	let timer: ReturnType<typeof setTimeout>;
	function typed(value: string) {
		clearTimeout(timer);
		timer = setTimeout(() => set('name', value.trim()), 180);
	}

	const add = (list: File[]) => void uploads.add(list, { folder });
	function paste(event: ClipboardEvent) {
		const list = pastedFiles(event.clipboardData);
		if (canEdit && list.length) add(list);
	}
</script>

<svelte:window onpaste={paste} />
<svelte:head><title>{m.files()} – Racklore</title></svelte:head>

<div class="page">
	<DropZone enabled={canEdit} onfiles={add}>
		{#snippet children(pick)}
			{#if current && !filtered}
				<nav class="crumbs muted" aria-label={m.file_place()}>
					<a href="/files">{m.files()}</a>{#each path.slice(0, -1) as f (f.id)}<span aria-hidden="true">/</span><a href="/files?folder={f.id}">{f.title}</a>{/each}
				</nav>
			{/if}
			<div class="head">
				<h1>{filtered ? m.files() : (current?.title ?? m.files())}</h1>
				{#if canEdit}
					<div class="actions">
						<button class="primary" onclick={pick}><Icon name="upload" />{m.upload()}</button>
						{#if !filtered}
							<button onclick={() => (editing = { id: '', parentId: folder, title: '' })}><Icon name="plus" />{m.folder()}</button>
							{#if current}
								<button onclick={() => (editing = { id: current.id, parentId: current.parentId, title: current.title })}>{m.edit()}</button>
								<button class="danger" onclick={() => (deleting = current)}>{m.delete()}</button>
							{/if}
						{/if}
					</div>
				{/if}
			</div>
			<div class="filters">
				<input type="search" value={name} oninput={(e) => typed(e.currentTarget.value)} aria-label={m.files_filter_name()} placeholder={m.files_filter_name()} maxlength="200" />
				<select aria-label={m.file_category()} value={category} onchange={(e) => set('category', e.currentTarget.value)}>
					<option value="">{m.files_all_categories()}</option>
					{#each fileCategories as c (c)}<option value={c}>{fileCategoryLabel(c)}</option>{/each}
				</select>
				<select aria-label={m.tags()} value={tag} onchange={(e) => set('tag', e.currentTarget.value)}>
					<option value="">{m.search_tag()}</option>
					{#if tag && !tags.includes(tag)}<option value={tag}>{tag}</option>{/if}
					{#each tags as t (t)}<option value={t}>{t}</option>{/each}
				</select>
			</div>

			{#if error}<p class="alert" role="alert">{error}</p>{/if}
			{#if filtered}
				<p class="muted">{m.files_results()}</p>
			{:else if subfolders.length}
				<ul>
					{#each subfolders as f (f.id)}<li><a href="/files?folder={f.id}"><Icon name="folder" />{f.title}</a></li>{/each}
				</ul>
			{/if}
			{#if files.length}
				<FileList {files} />
			{:else if !loading && !error && (filtered || !subfolders.length)}
				<p class="empty" role="status">{filtered ? m.files_none() : canEdit ? m.files_empty() : m.files_empty_read()}</p>
			{/if}
			{#if more}<p class="more"><button onclick={() => load(files.length)} disabled={loading}>{m.search_more()}</button></p>{/if}
		{/snippet}
	</DropZone>
</div>

{#if editing}
	{const f = $derived(editing)}
	<Dialog title={f.id ? m.file_folder_edit() : m.file_folder_new()} submit={m.save()} onclose={() => (editing = null)}
		onsubmit={async () => { await api.saveFileFolder(f.id, f.parentId, f.title); await loadFolders(); }}>
		{#snippet children(errors)}
			<TextField label={m.name()} bind:value={f.title} error={errors.title} maxlength={200} autocomplete="off" />
			<div><label for="{uid}-parent">{m.file_folder_parent()}</label><FileFolderSelect id="{uid}-parent" {folders} bind:value={f.parentId} exclude={f.id} /></div>
		{/snippet}
	</Dialog>
{/if}
{#if deleting}
	{const f = $derived(deleting)}
	<Dialog title={m.delete_title({ title: f.title })} submit={m.delete()} danger onclose={() => (deleting = null)}
		onsubmit={async () => { await api.removeFileFolder(f.id); await loadFolders(); workspace.notice = m.deleted(); await goto(f.parentId ? `/files?folder=${f.parentId}` : '/files'); }}>
		{#snippet children()}<p>{m.file_folder_delete_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	.crumbs { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 4px; font-size: 13px; }
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
	h1 { overflow-wrap: anywhere; }
	.filters { display: flex; flex-wrap: wrap; gap: 8px; margin: 14px 0; }
	.filters > * { flex: 1 1 160px; width: auto; }
	ul { border-top: 1px solid var(--line); }
	ul + :global(ul) { border-top: 0; }
	li a { display: flex; align-items: center; gap: 10px; min-height: 34px; padding: 0 8px; border-bottom: 1px solid var(--line); font-weight: 500; text-decoration: none; }
	li a:hover { background: var(--panel); }
	li a > :global(svg) { color: var(--muted); }
	.empty { padding: 36px 16px; border: 1px dashed var(--control); border-radius: var(--radius); text-align: center; }
	.more { margin-top: 12px; }
	.muted { margin-bottom: 8px; }
	@media (width < 720px) { .page { padding-inline: 14px; } }
</style>
