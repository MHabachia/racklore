<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api, ApiError, archiveUrl, type ImportJob, type ImportSummary } from '#lib/api/client.ts';
	import EntryPicker from '#lib/components/EntryPicker.svelte';
	import FolderSelect from '#lib/components/FolderSelect.svelte';
	import TextField from '#lib/components/TextField.svelte';
	import { errorText, fieldErrors, importWarning, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import { zip } from '#lib/zip.ts';

	const canImport = $derived(workspace.canEditRoot || workspace.nodes.some((n) => n.kind === 'folder' && n.canEdit));
	let source = $state<'markdown' | 'compose' | 'bookstack'>('markdown');
	let compose = $state('');
	let hostId = $state('');
	const carriers = ['host', 'vm', 'lxc', 'device'];
	let archive = $state.raw<Blob | null>(null);
	let access = $state({ url: '', tokenId: '', tokenSecret: '' });
	let parentId = $state('');
	let title = $state('');
	let summary = $state.raw<ImportSummary | null>(null);
	let job = $state.raw<ImportJob | null>(null);
	let share = $state(0);
	let busy = $state(false);
	let error = $state('');
	let fields = $state.raw<Record<string, string>>({});
	let timer: ReturnType<typeof setTimeout> | undefined;

	onDestroy(() => clearTimeout(timer));
	onMount(async () => {
		if (!workspace.canEditRoot) parentId = workspace.nodes.find((n) => n.kind === 'folder' && n.canEdit)?.id ?? '';
		try {
			await poll();
		} catch (e) {
			if (!(e instanceof ApiError && e.status === 404)) error = errorText(e);
		}
	});

	async function poll() {
		const before = job;
		job = await api.importJob();
		if (job.state === 'running') timer = setTimeout(() => void attempt(poll), 1000);
		else if (before) await workspace.refreshTree();
	}

	async function attempt(action: () => Promise<unknown>) {
		error = '';
		fields = {};
		try {
			await action();
		} catch (e) {
			error = errorText(e);
			fields = fieldErrors(e);
		}
	}
	async function exclusive(action: () => Promise<unknown>) {
		busy = true;
		await attempt(action);
		busy = false;
		share = 0;
	}

	async function choose(files: FileList | null, folder: boolean) {
		if (!files?.length) return;
		summary = null;
		await exclusive(async () => {
			const list = [...files];
			archive = folder ? await zip(list.map((f) => ({ path: f.webkitRelativePath, data: f }))) : list[0]!;
			title ||= folder ? list[0]!.webkitRelativePath.split('/')[0]! : list[0]!.name.replace(/\.zip$/i, '');
			summary = (await api.importMarkdown(archive, { parent: '', title: '', dryRun: true }, (s) => (share = s))).summary ?? null;
		});
	}
	const composeInput = () => ({ content: compose, parentId, title, hostId, locale: getLocale() });
	const readCompose = (event: SubmitEvent) => {
		event.preventDefault();
		summary = null;
		void exclusive(async () => {
			summary = await api.composePreview(composeInput());
			title ||= summary.title;
		});
	};
	async function pickCompose(files: FileList | null) {
		if (!files?.[0]) return;
		await attempt(async () => {
			compose = await files[0]!.text();
			summary = null;
			title = '';
		});
	}
	const inspect = (event: SubmitEvent) => {
		event.preventDefault();
		void exclusive(async () => {
			summary = await api.previewBookStack(access);
			title ||= 'BookStack';
		});
	};
	const start = (event: SubmitEvent) => {
		event.preventDefault();
		void exclusive(async () => {
			if (source === 'bookstack') job = await api.importBookStack({ ...access, parentId, title });
			else if (source === 'compose') job = await api.importCompose(composeInput());
			else if (archive) job = (await api.importMarkdown(archive, { parent: parentId, title, dryRun: false }, (s) => (share = s))).job ?? null;
			access.tokenSecret = '';
			summary = archive = null;
			compose = '';
			timer = setTimeout(() => void attempt(poll), 500);
		});
	};
</script>

<svelte:head><title>{m.transfer()} – Racklore</title></svelte:head>

{#snippet warnings(list: ImportSummary['warnings'])}
	{#if list.length}
		<details><summary>{m.import_warnings({ count: list.length })}</summary>
			<ul>{#each list as w, i (i)}<li>{importWarning(w.code)}: <span class="mono">{w.subject}</span></li>{/each}</ul>
		</details>
	{/if}
{/snippet}

<div class="page">
	<h1>{m.transfer()}</h1>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}

	{#if job}
		<section class="job stack" role="status">
			{#if job.state === 'running'}
				<p>{job.total ? m.import_running({ done: job.done, total: job.total }) : m.import_reading()}</p>
				<progress max={job.total || 1} value={job.total ? job.done : undefined}></progress>
				<div><button onclick={() => attempt(() => api.cancelImport())}>{m.import_cancel()}</button></div>
			{:else if job.state === 'done'}
				<p>{m.import_done()} <a href="/f/{job.folderId}">{m.import_open()}</a></p>
			{:else if job.state === 'canceled'}<p>{m.import_canceled()}</p>
			{:else}<p>{m.import_failed()} {errorText(new ApiError(0, ['internal', 'forbidden', 'storage_full'].includes(job.error) ? job.error : `source_${job.error}`))}</p>{/if}
			{@render warnings(job.warnings)}
		</section>
	{/if}

	{#if canImport && job?.state !== 'running'}
		<section class="stack">
			<h2>{m.import()}</h2>
			<div class="actions" role="group" aria-label={m.import_source()}>
				<button aria-pressed={source === 'markdown'} onclick={() => { source = 'markdown'; summary = null; }}>Markdown</button>
				<button aria-pressed={source === 'compose'} onclick={() => { source = 'compose'; summary = null; }}>Docker Compose</button>
				{#if workspace.user?.admin}<button aria-pressed={source === 'bookstack'} onclick={() => { source = 'bookstack'; summary = null; }}>BookStack</button>{/if}
			</div>
			{#if source === 'markdown'}
				<p class="muted">{m.import_markdown_text()}</p>
				<div class="two">
					<div><label for="import-zip">{m.import_zip()}</label><input id="import-zip" type="file" accept=".zip,application/zip" disabled={busy} onchange={(e) => choose(e.currentTarget.files, false)} /></div>
					<div><label for="import-folder">{m.import_folder()}</label><input id="import-folder" type="file" webkitdirectory disabled={busy} onchange={(e) => choose(e.currentTarget.files, true)} /></div>
				</div>
			{:else if source === 'compose'}
				<form class="stack" onsubmit={readCompose}>
					<p class="muted">{m.import_compose_text()}</p>
					<div><label for="compose-file">{m.import_compose_file()}</label><input id="compose-file" type="file" accept=".yml,.yaml" disabled={busy} onchange={(e) => pickCompose(e.currentTarget.files)} /></div>
					<div><label for="compose-text">{m.import_compose_paste()}</label><textarea id="compose-text" class="mono" rows="10" bind:value={compose} oninput={() => (summary = null)} spellcheck="false" required></textarea></div>
					<EntryPicker label={m.import_compose_host()} bind:value={hostId} filter={(n) => carriers.includes(n.typeId)} />
					<div><button disabled={busy || !compose.trim()}>{m.import_inspect()}</button></div>
				</form>
			{:else}
				<form class="stack" onsubmit={inspect}>
					<p class="muted">{m.import_bookstack_text()}</p>
					<TextField label={m.address()} type="url" class="mono" bind:value={access.url} placeholder="https://bookstack.lan" required error={fields.url} />
					<div class="two">
						<TextField label={m.bookstack_token_id()} class="mono" bind:value={access.tokenId} autocomplete="off" required />
						<TextField label={m.bookstack_token_secret()} type="password" bind:value={access.tokenSecret} autocomplete="off" required error={fields.tokenSecret} />
					</div>
					<div><button disabled={busy}>{m.import_inspect()}</button></div>
				</form>
			{/if}
			{#if busy}<p class="muted" role="status">{share ? m.import_uploading({ percent: Math.round(share * 100) }) : `${m.loading()} …`}</p>{/if}
			{#if summary}
				<form class="stack result" onsubmit={start}>
					<p><strong>{m.import_summary({ entries: summary.entries, folders: summary.folders, files: summary.files })}</strong></p>
					{#if summary.plan.length}
						<table>
							<thead><tr><th>{m.title()}</th><th>{m.type()}</th><th>{m.properties()}</th></tr></thead>
							<tbody>{#each summary.plan as p, i (i)}<tr><td>{p.title}</td><td>{workspace.typeById.has(p.typeId) ? typeName(workspace.typeById.get(p.typeId)!) : p.typeId}</td><td class="mono">{p.detail}</td></tr>{/each}</tbody>
						</table>
						<p class="muted">{m.import_links({ count: summary.links })}</p>
					{:else if summary.sample.length}<details><summary>{m.import_sample()}</summary><ul>{#each summary.sample as s, i (i)}<li class="mono">{s}</li>{/each}</ul></details>{/if}
					{@render warnings(summary.warnings)}
					<div class="two">
						<TextField label={m.import_title()} bind:value={title} maxlength={200} required error={fields.title} />
						<div><label for="import-parent">{m.location()}</label><FolderSelect id="import-parent" bind:value={parentId} /></div>
					</div>
					<div>
						<p class="muted">{m.import_rights()}</p>
					</div>
					<div><button class="primary" disabled={busy}>{m.import_start()}</button></div>
				</form>
			{/if}
		</section>
	{/if}

	<section class="stack">
		<h2>{m.export()}</h2>
		<p class="muted">{m.export_text()}</p>
		<div class="actions">
			<a class="button" href={archiveUrl('', 'markdown')} download>{m.export_all({ format: 'Markdown' })}</a>
			<a class="button" href={archiveUrl('', 'html')} download>{m.export_all({ format: 'HTML' })}</a>
		</div>
	</section>
</div>

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	section { margin-top: 24px; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
	button[aria-pressed='true'] { border-color: var(--accent); background: var(--raised); }
	.job, .result { padding: 12px 14px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); }
	table { width: 100%; border-collapse: collapse; }
	th { color: var(--muted); font-size: 12.5px; font-weight: 400; text-align: left; }
	th, td { padding: 4px 8px 4px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
	progress { width: 100%; accent-color: var(--accent); }
	details ul { max-height: 260px; margin-top: 6px; overflow: auto; }
	details li { padding: 2px 0; overflow-wrap: anywhere; }
	summary { cursor: pointer; }
	a:not(.button) { color: var(--accent); }
	@container main (width < 560px) { .two { grid-template-columns: minmax(0, 1fr); } }
</style>
