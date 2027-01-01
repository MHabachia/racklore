<script lang="ts" module>
	export type QuickField = 'status' | 'tags' | 'addresses' | 'icon';
</script>

<script lang="ts">
	// Ein Feld ändern, ohne den Eintrag zu öffnen. Liegt in der obersten Ebene, damit rollende Tabellen nichts abschneiden.
	import { onMount } from 'svelte';
	import { api, ApiError, type Entry, type EntryInput } from '#lib/api/client.ts';
	import { splitList } from '#lib/format.ts';
	import { toInput } from '#lib/input.ts';
	import { errorText, fieldErrors, statusLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { undoLook, undoStatus, undoTags, type Step } from '#lib/undo.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import { pickIcon } from '#lib/icons.ts';
	import Icon from './Icon.svelte';
	import IconGrid from './IconGrid.svelte';
	import Led from './Led.svelte';
	import TagInput from './TagInput.svelte';

	interface Props {
		id: string;
		title: string;
		status: string;
		field: QuickField;
		anchor: HTMLElement;
		onclose: () => void;
		onsaved: () => unknown;
	}
	let { id, title, status, field, anchor, onclose, onsaved }: Props = $props();

	const uid = $props.id();
	const statuses = ['', 'planned', 'active', 'maintenance', 'offline', 'retired'];
	const label = $derived({ status: m.quick_status, tags: m.quick_tags, addresses: m.quick_addresses, icon: m.quick_icon }[field]({ title }));
	// Ist hier nichts mehr, wurde das Feld schon ersetzt. Das Ereignis zum Schließen kommt verspätet und gälte sonst dem nächsten.
	let panel: HTMLDivElement;
	let entry = $state.raw<Entry | null>(null);
	let input = $state<EntryInput | null>(null);
	let busy = $state(false);
	let error = $state('');
	let errors = $state.raw<Record<string, string>>({});

	function place() {
		const at = anchor.getBoundingClientRect();
		const { offsetWidth: w, offsetHeight: h } = panel;
		const below = at.bottom + 6;
		panel.style.left = `${Math.max(8, Math.min(at.left, innerWidth - w - 8))}px`;
		panel.style.top = `${below + h <= innerHeight - 8 ? below : Math.max(8, at.top - h - 6)}px`;
	}
	async function load() {
		entry = await api.entry(id);
		const next = toInput(entry, workspace.typeById.get(entry.typeId));
		if (field === 'addresses' && !next.interfaces.length) next.interfaces.push({ name: '', mac: '', addresses: [] });
		input = next;
	}
	onMount(async () => {
		panel.showPopover();
		place();
		if (field !== 'status') {
			try {
				await load();
			} catch (e) {
				error = errorText(e);
			}
		}
		requestAnimationFrame(() => {
			if (!panel) return; // inzwischen geschlossen
			place();
			(panel.querySelector<HTMLElement>('[aria-pressed=true]') ?? panel.querySelector<HTMLElement>('input, .choice'))?.focus();
		});
	});

	async function done(change?: { text: string; step: Step }) {
		if (change) workspace.offerUndo(change.text, [change.step]);
		else workspace.undoable = [];
		await onsaved();
		await workspace.refreshTree();
		panel?.hidePopover();
	}
	async function setStatus(next: string) {
		if (busy) return;
		busy = true;
		error = '';
		try {
			if (next === status) return panel.hidePopover();
			await api.setStatus(id, next);
			await done({ text: m.status_changed({ title, status: statusLabel(next) }), step: undoStatus(api, { id, title }, status, next) });
		} catch (e) {
			error = errorText(e);
		} finally {
			busy = false;
		}
	}
	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!entry || !input || busy) return;
		busy = true;
		error = '';
		errors = {};
		const content = $state.snapshot(input);
		// Eine leer gelassene Zeile ist keine Schnittstelle.
		content.interfaces = content.interfaces.filter((n) => n.name || n.mac || n.addresses.length);
		try {
			await api.updateEntry(id, entry.revision, content);
			if (field === 'icon') {
				const [from, to] = [entry.icon, content.icon ?? ''];
				await done(from === to ? undefined : { text: m.icon_changed({ title }), step: undoLook(api, workspace.typeById, { id, title }, 'icon', from, to) });
				return;
			}
			const [old, now] = [entry.tags, content.tags ?? []];
			const change = { added: now.filter((t) => !old.includes(t)), removed: old.filter((t) => !now.includes(t)) };
			const changed = field === 'tags' && change.added.length + change.removed.length > 0;
			await done(changed ? { text: m.saved(), step: undoTags(api, workspace.typeById, { id, title }, change) } : undefined);
		} catch (e) {
			error = errorText(e);
			errors = fieldErrors(e);
			if (e instanceof ApiError && e.code === 'revision_conflict') {
				try {
					await load();
					error = m.quick_conflict();
				} catch (again) {
					error = errorText(again);
				}
			}
		} finally {
			busy = false;
		}
	}
</script>

<svelte:window onresize={place} />
<div class="panel" bind:this={panel} popover="auto" role="dialog" aria-label={label} ontoggle={(e) => { if (e.newState === 'closed' && panel) onclose(); }}>
	<form novalidate onsubmit={save}>
		{#if field === 'status'}
			{#each statuses as s (s)}
				<button type="button" class="quiet choice" aria-pressed={s === status} disabled={busy} onclick={() => setStatus(s)}>
					<span class="dot"><Led status={s} /></span>{statusLabel(s)}{#if s === status}<Icon name="check" size={14} />{/if}
				</button>
			{/each}
		{:else if input}
			{#if field === 'icon'}<IconGrid bind:value={() => input?.icon ?? '', (v) => { if (input) input.icon = v; }} {label} fallback={pickIcon('', entry?.deviceType, workspace.typeById.get(entry?.typeId ?? '')?.icon)} />
			{:else if field === 'tags'}<TagInput bind:value={() => input?.tags ?? [], (v) => { if (input) input.tags = v; }} />
			{:else}
				{#each input.interfaces as nic, i (nic)}
					{const problem = $derived(Object.entries(errors).find(([k]) => k.startsWith(`interfaces[${i}]`))?.[1])}
					<div>
						<label for="{uid}-{i}">{nic.name ? `${m.nic_ips()}, ${nic.name}` : m.nic_ips()}</label>
						<input id="{uid}-{i}" class="mono" value={nic.addresses.join(', ')} onchange={(e) => (nic.addresses = splitList(e.currentTarget.value))} aria-invalid={!!problem} autocomplete="off" spellcheck="false" />
						{#if problem}<p class="problem">{problem}</p>{/if}
					</div>
				{/each}
			{/if}
			<div class="actions end">
				<button type="button" onclick={() => panel.hidePopover()}>{m.cancel()}</button>
				<button class="primary" disabled={busy}>{m.save()}</button>
			</div>
		{:else if !error}<p class="muted" role="status">{m.loading()} …</p>{/if}
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
	</form>
</div>

<style>
	.panel { position: fixed; inset: auto; width: 300px; max-width: calc(100vw - 16px); max-height: calc(100vh - 16px); margin: 0; padding: 12px; overflow: auto; border: 1px solid var(--line); border-radius: 10px; background: var(--pop); box-shadow: var(--shadow); color: var(--text); font-size: 14px; }
	form { display: grid; gap: 10px; }
	.panel:has(.choice) { width: 210px; padding: 6px; }
	form:has(.choice) { gap: 2px; }
	.choice { justify-content: flex-start; gap: 10px; font-weight: 450; }
	.choice :global(svg:last-child) { margin-left: auto; }
	.dot { display: inline-grid; width: 14px; }
	.dot :global(svg:last-child) { margin: 0; }
</style>
