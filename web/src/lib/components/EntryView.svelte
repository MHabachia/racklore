<script lang="ts">
	import { beforeNavigate, goto } from '$app/navigation';
	import { onDestroy, onMount, untrack } from 'svelte';
	import { api, ApiError, type Draft, type Entry, type EntryInput, type Finding } from '#lib/api/client.ts';
	import { commands } from '#lib/commands.svelte.ts';
	import { describe } from '#lib/describe.ts';
	import { DraftSaver } from '#lib/draft.svelte.ts';
	import BodyEditor from '#lib/editor/BodyEditor.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { toInput } from '#lib/input.ts';
	import { errorText, fieldErrors, fieldLabel, statusLabel, typeName } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { replaceSecret } from '#lib/secrets.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Attachments from './Attachments.svelte';
	import Backlinks from './Backlinks.svelte';
	import Breadcrumb from './Breadcrumb.svelte';
	import Comments from './Comments.svelte';
	import Diff from './Diff.svelte';
	import EntryCare from './EntryCare.svelte';
	import EntryFinds from './EntryFinds.svelte';
	import FieldInput from './FieldInput.svelte';
	import History from './History.svelte';
	import Icon from './Icon.svelte';
	import TypeIcon from './TypeIcon.svelte';
	import Led from './Led.svelte';
	import MarkButtons from './MarkButtons.svelte';
	import NodeMenu from './NodeMenu.svelte';
	import NotFound from './NotFound.svelte';
	import Properties from './Properties.svelte';
	import Prose from './Prose.svelte';
	import RackPlacement from './RackPlacement.svelte';
	import QuickEdit, { type QuickField } from './QuickEdit.svelte';
	import Reach from './Reach.svelte';
	import Relations from './Relations.svelte';
	import SecretHints from './SecretHints.svelte';
	import StructuredInput from './StructuredInput.svelte';
	import Tabs from './Tabs.svelte';
	import Cables from './Cables.svelte';
	import NetPath from './NetPath.svelte';
	import TagInput from './TagInput.svelte';

	let { id }: { id: string } = $props();

	const statuses = ['', 'planned', 'active', 'maintenance', 'offline', 'retired'] as const;
	const wide = matchMedia('(min-width: 1100px)');

	let entry = $state.raw<Entry | null>(null);
	let draft = $state<EntryInput | null>(null);
	let original = '';
	let base = 0; // Fassung, auf der die Bearbeitung beruht
	let stored = $state.raw<Draft | null>(null);
	type Tab = 'page' | 'relations' | 'files' | 'history';
	let tab = $state<Tab>('page');
	let relationCount = $state(0);
	let cableCount = $state(0);
	let cabling = $state(0);
	let fileCount = $state(0);
	let theirs = $state.raw<Entry | null>(null);
	let missing = $state(false);
	let loadError = $state('');
	let error = $state('');
	let errors = $state.raw<Record<string, string>>({});
	let busy = $state(false);
	let propsOpen = $state(wide.matches);
	let manager = $state('');
	let quick = $state.raw<{ field: QuickField; anchor: HTMLElement } | null>(null);
	let bodyVersion = $state(0); // die Editoren lesen ihren Text nur beim Start

	const type = $derived(entry ? workspace.typeById.get(entry.typeId) : undefined);
	// svelte-ignore state_referenced_locally
	const saver = new DraftSaver(id); // die Seite erzeugt die Ansicht je Eintrag neu
	onDestroy(() => void saver.end());
	const address = $derived(entry?.interfaces.flatMap((n) => n.addresses)[0]);
	const dirty = () => draft !== null && JSON.stringify(draft) !== original;

	async function load() {
		loadError = '';
		try {
			entry = await api.entry(id);
			api.visit(id).catch(console.error); // nur für die eigene Liste, Fehler stören nicht
			if (entry.canEdit) {
				const d = await api.draft(id);
				stored = d.draft ?? null;
				saver.editors = d.editors;
			}
		} catch (e) {
			if (e instanceof ApiError && (e.status === 404 || e.status === 422)) missing = true;
			else loadError = errorText(e);
		}
	}
	onMount(() => {
		void load();
		api.features().then((f) => (manager = f.passwordManager), console.error); // ohne Adresse bleibt es bei einem Hinweis
	});

	const check = $derived(workspace.checks.get(id));
	$effect(() => {
		if (!entry || draft) return;
		return commands.offer([
			...(entry.canEdit ? [{ id: 'edit', label: m.edit(), icon: 'note', keys: 'e', run: edit }] : []),
			{ id: 'history', label: m.history(), icon: 'runbook', keys: 'v', run: () => (tab = tab === 'history' ? 'page' : 'history') },
			{ id: 'props', label: m.props_toggle(), icon: 'panel', keys: ']', run: () => (propsOpen = !propsOpen) },
			{ id: 'around', label: m.map_around(), icon: 'map', run: () => void goto(`/map?root=${id}`) }
		]);
	});

	$effect(() => {
		// Beim Bearbeiten nicht, das Speichern erkennt andere Stände selbst.
		if (workspace.restored && untrack(() => entry && !draft)) refresh().catch((e) => (workspace.notice = errorText(e)));
	});
	async function refresh() {
		entry = await api.entry(id);
	}

	async function dismiss(f: Finding) {
		try {
			await api.dismissSecret(id, f.fingerprint);
			saver.secrets = saver.secrets.filter((s) => s.fingerprint !== f.fingerprint);
			if (entry) entry = { ...entry, secrets: entry.secrets.filter((s) => s.fingerprint !== f.fingerprint) };
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	/** Die gemeldete Stelle kann inzwischen gewandert sein, deshalb zuerst den aktuellen Text prüfen lassen. */
	async function replace(f: Finding) {
		if (!draft) return;
		const content = $state.snapshot(draft);
		try {
			const { secrets } = await api.saveDraft(id, base, content);
			const now = secrets.find((s) => s.fingerprint === f.fingerprint);
			saver.secrets = secrets.filter((s) => s !== now);
			if (!now || draft.body !== content.body) return;
			draft.body = replaceSecret(content.body, now, m.secrets_manager(), manager);
			bodyVersion++;
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	function edit() {
		if (!entry) return;
		tab = 'page';
		const current = toInput(entry, type);
		original = JSON.stringify(current);
		base = stored?.revision ?? entry.revision;
		draft = stored ? { ...current, ...stored.content, tags: stored.content.tags ?? [] } : current;
		saver.begin(JSON.stringify(draft), saver.editors);
		saver.secrets = entry.secrets;
		clear();
	}

	$effect(() => {
		if (draft && !theirs) saver.changed(base, $state.snapshot(draft));
	});

	async function discard() {
		await saver.end();
		try {
			await api.removeDraft(id);
			stored = null;
		} catch (e) {
			error = errorText(e);
		}
	}

	function clear() {
		error = '';
		errors = {};
		theirs = null;
	}

	async function cancel() {
		if (dirty() && !confirm(m.discard_confirm())) return;
		draft = null;
		clear();
		await discard();
	}

	async function save(revision = base) {
		if (!draft || busy) return;
		busy = true;
		clear();
		try {
			await saver.end();
			entry = await api.updateEntry(id, revision, $state.snapshot(draft));
			draft = stored = null;
			workspace.notice = m.saved();
			workspace.undoable = [];
			await workspace.refreshTree();
		} catch (e) {
			error = errorText(e);
			errors = fieldErrors(e);
			if (e instanceof ApiError && e.code === 'revision_conflict') await showConflict();
			// Fehler in der eingeklappten Leiste wären sonst unsichtbar.
			if (Object.keys(errors).some((k) => k !== 'title' && k !== 'body')) propsOpen = true;
			if (draft) saver.begin('', saver.editors); // der Stand ist nicht gespeichert, also als Entwurf sichern
		} finally {
			busy = false;
		}
	}

	async function showConflict() {
		try {
			theirs = await api.entry(id);
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}

	async function takeTheirs() {
		entry = theirs;
		draft = null;
		clear();
		await discard();
		edit();
	}

	/** Weiter am eigenen Text arbeiten; das nächste Speichern ersetzt den verglichenen Stand. */
	function keepMine() {
		base = theirs!.revision;
		entry = theirs;
		clear();
	}

	beforeNavigate((navigation) => {
		// Ein gesicherter Entwurf wartet beim nächsten Öffnen, dann geht nichts verloren.
		if (!dirty() || saver.isSaved(JSON.stringify(draft))) return;
		if (navigation.type === 'leave') navigation.cancel(); // Browser fragt selbst nach
		else if (!confirm(m.unsaved())) navigation.cancel();
	});

	function keydown(event: KeyboardEvent) {
		if (draft && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
			event.preventDefault();
			// Listen und Ports übernehmen ihre Eingabe erst beim Verlassen des Feldes.
			if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
			void save();
		}
	}
</script>

<svelte:window onkeydown={keydown} />
<svelte:head><title>{entry?.title ?? m.loading()} – Racklore</title></svelte:head>

{#if missing}
	<NotFound />
{:else if loadError}
	<div class="page stack"><p class="alert" role="alert">{loadError}</p><p><button onclick={load}>{m.retry()}</button></p></div>
{:else if !entry || !type}
	<p class="page muted" role="status">{m.loading()} …</p>
{:else}
	<div class={['split', { open: propsOpen }]}>
		<article class="page">
			<Breadcrumb {id} />
			<div class="plate">
				{#if entry.canEdit && !draft}
					<button class="quiet look" title={m.quick_icon({ title: entry.title })} aria-label={m.quick_icon({ title: entry.title })} onclick={(e) => (quick = { field: 'icon', anchor: e.currentTarget })}><TypeIcon name={workspace.icon(entry)} tile="large" /><span class="pen"><Icon name="pen" size={11} /></span></button>
				{:else}<TypeIcon name={workspace.icon(entry)} tile="large" />{/if}
				<div class="name">
					{#if draft}
						<input class="edit-title" bind:value={draft.title} aria-label={m.title()} maxlength="200" aria-invalid={!!errors.title} />
					{:else}
						<h1>{entry.title}</h1>
					{/if}
					<div class="meta">
						<span class="muted">{typeName(type)}</span>
						{#if draft}
							<select bind:value={draft.status} aria-label={m.status()}>
								{#each statuses as s (s)}<option value={s}>{statusLabel(s)}</option>{/each}
							</select>
						{:else}
							{#if entry.canEdit}<button class="quiet status" onclick={(e) => (quick = { field: 'status', anchor: e.currentTarget })}><Led status={entry.status} label />{#if !entry.status}<span class="muted">{statusLabel('')}</span>{/if}<span class="visually-hidden">, {m.quick_status({ title: entry.title })}</span><Icon name="down" size={12} /></button>
							{:else}<Led status={entry.status} label />{/if}
							{#if check}<Reach {check} />{/if}
							{#if address}<span class="mono">{address}</span>{/if}
						{/if}
					</div>
				</div>
				<div class="actions">
					{#if draft}
						<button onclick={cancel}>{m.cancel()}</button>
						<button class="primary" onclick={() => save()} disabled={busy}>{m.save()}</button>
					{:else}
						<MarkButtons {id} />
						<NodeMenu node={entry} />
					{/if}
					<button class="icon" onclick={() => (propsOpen = !propsOpen)} aria-label={m.props_toggle()} title={m.props_toggle()} aria-expanded={propsOpen} aria-controls="props"><Icon name="panel" /></button>
					{#if !draft && entry.canEdit}<button class="primary" onclick={edit}><Icon name="pen" size={15} />{m.edit()}</button>{/if}
				</div>
			</div>
			{#if errors.title}<p class="problem">{errors.title}</p>{/if}
			{#if entry.canEdit && saver.editors.length}
				<p class="hint" role="status">{m.editing_now({ names: saver.editors.join(', ') })}</p>
			{/if}
			{#if !draft && stored}
				<div class="hint">
					<span>{m.draft_found({ when: formatRelative(stored.updatedAt, getLocale()) })}</span>
					<button onclick={edit}>{m.draft_continue()}</button>
					<button class="quiet" onclick={discard}>{m.draft_discard()}</button>
				</div>
			{/if}
			{#if draft && saver.state !== 'idle'}
				<p class="muted saved" role="status">{saver.state === 'saved' ? m.draft_saved() : m.draft_failed()}</p>
			{/if}
			{#if theirs && draft}
				<div class="alert stack" role="alert">
					<div><strong>{m.conflict_title()}</strong><p>{m.conflict_text()}</p></div>
					<Diff label={m.properties()} before={describe(toInput(theirs, type), type)} after={describe(draft, type)} />
					<Diff label={m.page()} before={theirs.body} after={draft.body} />
					<div class="actions">
						<button onclick={keepMine}>{m.conflict_mine()}</button>
						<button class="danger" onclick={takeTheirs}>{m.conflict_theirs()}</button>
					</div>
				</div>
			{/if}
			{#if error}<p class="alert" role="alert">{error}</p>{/if}

			{#if draft}
				<SecretHints findings={saver.secrets} ondismiss={dismiss} onreplace={replace} />
				{#key bodyVersion}<BodyEditor bind:value={draft.body} label={m.body_label()} entryId={id} />{/key}
				{#if errors.body}<p class="problem">{errors.body}</p>{/if}
			{:else}
				<Tabs bind:value={tab} items={[
					{ id: 'page', label: m.page() },
					{ id: 'relations', label: m.relations(), count: relationCount + cableCount },
					{ id: 'files', label: m.files(), count: fileCount },
					{ id: 'history', label: m.history() }
				]} />
				<div class="panel" role="tabpanel" id="panel-page" aria-labelledby="tab-page" hidden={tab !== 'page'}>
					<SecretHints findings={entry.secrets} ondismiss={dismiss} onedit={edit} />
					{#if entry.html}<Prose html={entry.html} />
					{:else}
						<div class="blank"><p class="muted">{m.body_empty()}</p>{#if entry.canEdit}<button onclick={edit}>{m.write_page()}</button>{/if}</div>
					{/if}
					<p class="muted changed">
						{entry.updatedBy
							? m.updated_by({ when: formatRelative(entry.updatedAt, getLocale()), who: entry.updatedBy })
							: m.updated({ when: formatRelative(entry.updatedAt, getLocale()) })}
					</p>
					<Comments {id} canManage={entry.canManage} />
				</div>
				<!-- Verborgene Reiter bleiben geladen, damit ihre Anzahl stimmt. -->
				<div class="panel" role="tabpanel" id="panel-relations" aria-labelledby="tab-relations" hidden={tab !== 'relations'}>
					<Relations {id} bind:count={relationCount}>
						<a class="button" href="/map?root={id}"><Icon name="map" />{m.map_around()}</a>
						{#if type.category !== 'doc'}<a class="button" href="/map?root={id}&impact={id}"><Icon name="incident" />{m.impact()}</a>{/if}
					</Relations>
					{#if type.category !== 'doc'}
						<Cables {id} bind:count={cableCount} onchanged={() => cabling++} />
						<NetPath {id} version={cabling} />
						<p class="show"><a class="button" href="/map/plan?entry={id}"><Icon name="map" />{m.plan_open()}</a></p>
					{/if}
					{#key entry.revision}<Backlinks {id} />{/key}
				</div>
				<div class="panel" role="tabpanel" id="panel-files" aria-labelledby="tab-files" hidden={tab !== 'files'}>
					{#key entry.revision}<Attachments {id} canEdit={entry.canEdit} bind:count={fileCount} />{/key}
				</div>
				<div class="panel" role="tabpanel" id="panel-history" aria-labelledby="tab-history" hidden={tab !== 'history'}>
					{#if tab === 'history'}{#key entry.revision}<History {entry} {type} onrestore={(e) => { entry = e; tab = 'page'; workspace.notice = m.restored(); void workspace.refreshTree(); }} />{/key}{/if}
				</div>
			{/if}
		</article>

		<aside id="props" hidden={!propsOpen} aria-label={m.properties()}>
			<div class="aside-head">
				<h2>{m.properties()}</h2>
				<!-- Bei schmalen Fenstern verdeckt die Leiste den Knopf neben dem Titel. -->
				{#if draft}<button class="primary narrow save" onclick={() => save()} disabled={busy}>{m.save()}</button>{/if}
				<button class="icon narrow" onclick={() => (propsOpen = false)} aria-label={m.close()}><Icon name="close" /></button>
			</div>
			{#if draft}
				<div class="stack">
					<TagInput bind:value={() => draft?.tags ?? [], (v) => { if (draft) draft.tags = v; }} />
					{#each type.fields as f (f.id)}
						{#if f.kind === 'interfaces' || f.kind === 'ports'}
							<StructuredInput kind={f.kind} label={fieldLabel(type, f)} bind:interfaces={draft.interfaces} bind:ports={draft.ports} {errors} />
						{:else}
							<FieldInput {type} field={f} bind:value={() => draft?.fields[f.key] ?? '', (v) => { if (draft) draft.fields[f.key] = v; }} error={errors[`fields.${f.key}`]} />
						{/if}
					{/each}
				</div>
				<Attachments {id} canEdit={entry.canEdit} />
			{:else}
				<Properties {entry} {type} onedit={entry.canEdit ? (field, anchor) => (quick = { field, anchor }) : undefined} />
				{#if type.category !== 'doc' && type.id !== 'rack'}<RackPlacement {id} canEdit={entry.canEdit} />{/if}
				{#key entry.revision}<EntryCare {entry} onchanged={refresh} /><EntryFinds {entry} onchanged={refresh} />{/key}
			{/if}
		</aside>
	</div>
	{#if quick}{#key quick}<QuickEdit {id} title={entry.title} status={entry.status} {...quick} onclose={() => (quick = null)} onsaved={refresh} />{/key}{/if}
{/if}

<style>
	.show { margin: 14px 0 22px; }
	.split { display: grid; grid-template-columns: minmax(0, 1fr); min-height: 100%; }
	.split.open { grid-template-columns: minmax(0, 1fr) 330px; }
	.page { min-width: 0; width: 100%; max-width: 1040px; margin-inline: auto; padding: 22px 32px 48px; }
	.plate { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 12px 16px; margin: 4px 0 20px; }
	.name { flex: 1 1 200px; min-width: 0; }
	h1 { overflow-wrap: anywhere; }
	.look { position: relative; min-height: 0; padding: 0; border-radius: 12px; }
	.pen { position: absolute; right: -4px; bottom: -4px; display: grid; place-items: center; width: 20px; height: 20px; border: 1px solid var(--line); border-radius: 50%; background: var(--pop); color: var(--muted); }
	.look:is(:hover, :focus-visible) .pen { color: var(--text); }
	.plate .actions { align-items: center; gap: 4px; }
	.plate .actions .primary { margin-left: 6px; }
	.edit-title { min-height: 40px; font-size: 20px; font-weight: 600; }
	.meta { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 16px; min-height: 24px; margin-top: 4px; }
	.meta select { width: auto; }
	.meta .status { min-height: 26px; margin-inline: -8px; padding: 0 8px; font-weight: 400; }
	.panel { padding-top: 22px; }
	.blank { display: grid; justify-items: start; gap: 14px; padding: 28px 0; }
	.changed { margin-top: 28px; font-size: 13px; }
	.alert { margin-bottom: 14px; }
	.hint { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin-bottom: 14px; padding: 6px 12px; border-radius: var(--radius); background: var(--panel); box-shadow: inset 3px 0 var(--info); }
	.saved { margin-bottom: 6px; font-size: 12.5px; }
	aside { min-width: 0; padding: 24px 22px 40px; border-left: 1px solid var(--line); }
	aside[hidden] { display: none; }
	.aside-head { display: flex; align-items: center; justify-content: space-between; min-height: 30px; margin-bottom: 8px; }
	.aside-head .narrow { display: none; }
	.save { margin-left: auto; }
	@media (width < 1100px) {
		.split.open { grid-template-columns: minmax(0, 1fr); }
		aside { position: fixed; inset: var(--top) 0 0 auto; z-index: 9; background: var(--bg); width: min(340px, 90vw); overflow-y: auto; box-shadow: var(--shadow); }
		.aside-head .narrow { display: inline-flex; }
	}
	@media (width < 720px) { .page { padding: 14px 16px 40px; } .plate .actions { width: 100%; } .plate .actions .primary { margin-left: auto; } }
</style>
