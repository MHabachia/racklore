<script lang="ts">
	import { api, type Entry, type EntryFinds } from '#lib/api/client.ts';
	import { describeFound } from '#lib/finds.ts';
	import { formatRelative } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';

	let { entry, onchanged }: { entry: Entry; onchanged: () => Promise<void> } = $props();
	let finds = $state.raw<EntryFinds | null>(null);
	let releasing = $state(false);

	const load = () => api.entryFinds(entry.id).then((f) => void (finds = f), (e) => void (workspace.notice = errorText(e)));
	$effect(() => {
		if (workspace.user?.admin && workspace.finds.sources) void load();
	});
	async function adopt(key: string) {
		try {
			await api.adoptFind(entry.id, key);
			await onchanged();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
</script>

{#if finds?.origins.length}
	<section>
		<div class="head">
			<h3>{m.found_section()}</h3>
			<Menu label={m.options_for({ name: m.found_section() })}>
				{#snippet trigger()}<Icon name="more" />{/snippet}
				{#snippet children()}<li><button onclick={() => (releasing = true)}>{m.found_release()}</button></li>{/snippet}
			</Menu>
		</div>
		{#if finds.missingSince}<p class="warn">{m.found_missing()}, {m.found_missing_since({ when: formatRelative(finds.missingSince, getLocale()) })}</p>{/if}
		<ul class="muted">{#each finds.origins as o, i (i)}<li>{m.found_seen({ name: o.name, when: formatRelative(o.lastSeen, getLocale()) })}</li>{/each}</ul>
		{#each finds.deviations as d (d.key)}
			{const text = $derived(describeFound(workspace.typeById.get(entry.typeId), d.key, d.found, getLocale()))}
			<div class="warn"><p><strong>{text.label}</strong><br />{m.found_value({ value: text.value })}</p>
				<button onclick={() => adopt(d.key)} aria-label={m.found_adopt_label({ field: text.label })}>{m.found_adopt()}</button></div>
		{/each}
	</section>
{/if}
{#if releasing}
	<Dialog title={m.found_release_title()} submit={m.found_release()} onclose={() => (releasing = false)} onsubmit={async () => { await api.releaseFinds(entry.id); await Promise.all([load(), workspace.refreshFinds()]); }}>
		{#snippet children()}<p>{m.found_release_text()}</p>{/snippet}
	</Dialog>
{/if}

<style>
	section { margin-top: 16px; }
	h3 { font-size: 13px; }
	.head { display: flex; align-items: center; justify-content: space-between; }
	.warn { display: grid; justify-items: start; gap: 6px; margin-top: 8px; padding: 8px 10px; border-radius: var(--radius); background: color-mix(in srgb, var(--warn) 10%, var(--bg)); box-shadow: inset 3px 0 var(--warn); overflow-wrap: anywhere; }
</style>
