<script lang="ts">
	import { goto } from '$app/navigation';
	import { api, type Hit, type TreeNode } from '#lib/api/client.ts';
	import { showKeys, type Command } from '#lib/commands.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { best, wordsOf } from '#lib/palette.ts';
	import { ancestors } from '#lib/tree.ts';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';

	let { commands, onclose }: { commands: Command[]; onclose: () => void } = $props();

	interface Item {
		key: string;
		group: string;
		icon: string;
		title: string;
		detail: string;
		keys?: string;
		run: () => void;
	}

	const uid = $props.id();
	let dialog: HTMLDialogElement;
	let query = $state('');
	let active = $state(0);
	let result = $state.raw<{ for: string; hits: Hit[] }>({ for: '', hits: [] });
	// Treffer zur vorigen Eingabe zählen nicht: Wer schnell tippt und Enter drückt, landete sonst am falschen Ort.
	const hits = $derived(result.for === query.trim() ? result.hits : []);
	let failed = $state(false);

	const words = $derived(wordsOf(query));
	const path = (n: TreeNode) => ancestors(workspace.byId, n.id).map((a) => a.title).join(' / ');
	const open = (href: string) => () => void goto(href);

	const items = $derived.by(() => {
		const out: Item[] = [];
		const found = words.length ? best(workspace.nodes, (n) => n.title, words, 8) : [];
		for (const n of found)
			out.push({ key: n.id, group: m.palette_entries(), icon: n.kind === 'folder' ? 'folder' : workspace.icon(n), title: n.title, detail: path(n), run: open(nodeHref(n)) });
		for (const h of hits) {
			if (found.some((n) => n.id === h.id)) continue;
			const text = h.snippet.map((s) => s.text).join('');
			out.push({ key: h.id, group: m.palette_content(), icon: h.kind === 'file' ? 'file' : h.kind === 'folder' ? 'folder' : workspace.icon(h),
				title: h.title, detail: text, run: open(h.kind === 'file' ? `/files/${h.id}` : nodeHref(h)) });
		}
		for (const c of words.length ? best(commands, (c) => c.label, words, 6) : commands)
			out.push({ key: c.id, group: m.palette_commands(), icon: c.icon, title: c.label, detail: '', keys: c.keys, run: c.run });
		if (words.length) out.push({ key: 'search', group: m.palette_commands(), icon: 'search', title: m.palette_search({ query: query.trim() }), detail: '', run: open(`/search?q=${encodeURIComponent(query.trim())}`) });
		return out;
	});
	const current = $derived(Math.min(active, items.length - 1));

	// Titel stehen schon im Speicher. Inhalte, Felder und IPs fragt die Palette erst nach einer Tipppause ab.
	$effect(() => {
		const q = query.trim();
		failed = false;
		if (q.length < 2) return;
		let stale = false;
		const timer = setTimeout(async () => {
			try {
				const found = (await api.search({ q, limit: 8 })).hits;
				if (!stale) result = { for: q, hits: found };
			} catch {
				if (!stale) failed = true;
			}
		}, 150);
		return () => {
			stale = true;
			clearTimeout(timer);
		};
	});

	function show(el: HTMLDialogElement) {
		el.showModal();
	}
	function choose(item: Item | undefined) {
		if (!item) return;
		dialog.close(); // gibt zuerst den Fokus zurück, dann läuft der Befehl
		item.run();
	}
	function keydown(event: KeyboardEvent) {
		const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
		if (step) {
			event.preventDefault();
			active = (current + step + items.length) % items.length;
			document.getElementById(`${uid}-${active}`)?.scrollIntoView({ block: 'nearest' });
		} else if (event.key === 'Enter' && !event.isComposing) {
			event.preventDefault();
			choose(items[current]);
		}
	}
</script>

<!-- Ein Klick neben die Palette schließt sie; mit der Tastatur geht das über Escape. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} {@attach show} {onclose} aria-label={m.palette()} onclick={(e) => { if (e.target === dialog) dialog.close(); }}>
	<div class="box">
		<div class="field">
			<Icon name="search" />
			<!-- svelte-ignore a11y_autofocus -->
			<input autofocus bind:value={query} oninput={() => (active = 0)} onkeydown={keydown} placeholder={m.palette_hint()} aria-label={m.palette_hint()} maxlength="200"
				role="combobox" aria-expanded="true" aria-controls="{uid}-list" aria-autocomplete="list" aria-activedescendant={items.length ? `${uid}-${current}` : undefined} autocomplete="off" spellcheck="false" />
		</div>
		<div class="list" id="{uid}-list" role="listbox" aria-label={m.palette()}>
			{#each items as item, i (item.key)}
				{#if item.group !== items[i - 1]?.group}<div class="group" role="presentation">{item.group}</div>{/if}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div id="{uid}-{i}" role="option" tabindex="-1" aria-selected={i === current} class={{ active: i === current }} onclick={() => choose(item)} onmousemove={() => (active = i)}>
					<Icon name={item.icon} />
					<span class="title">{item.title}</span>
					<span class="detail">{item.detail}</span>
					{#if item.keys}<kbd>{showKeys(item.keys)}</kbd>{/if}
				</div>
			{/each}
		</div>
		{#if failed}<p class="muted note" role="status">{m.palette_failed()}</p>{/if}
	</div>
</dialog>

<style>
	dialog { width: min(640px, calc(100vw - 24px)); margin-top: 10vh; padding: 0; border: 1px solid var(--line); border-radius: 12px; background: var(--pop); color: var(--text); }
	dialog::backdrop { background: var(--scrim); }
	.field { display: flex; align-items: center; gap: 10px; padding: 0 14px; border-bottom: 1px solid var(--line); }
	.field :global(svg) { color: var(--muted); }
	input:not([type='checkbox']) { min-height: 46px; padding: 0; border: 0; background: none; font-size: 16px; }
	input:focus { outline: none; }
	.field:focus-within { box-shadow: inset 0 -2px var(--accent); }
	.list { max-height: min(56vh, 460px); padding: 4px 0 8px; overflow-y: auto; }
	.group { padding: 8px 14px 3px; color: var(--muted); font-size: 12.5px; }
	[role='option'] { display: flex; align-items: center; gap: 10px; min-height: 32px; padding: 0 14px; cursor: pointer; }
	[role='option'] > :global(svg) { color: var(--muted); }
	.active { background: var(--raised); box-shadow: inset 3px 0 var(--accent); }
	.title { flex: none; max-width: 60%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.detail { flex: 1; min-width: 0; overflow: hidden; color: var(--muted); font-size: 12.5px; text-overflow: ellipsis; white-space: nowrap; }
	.note { padding: 0 14px 10px; font-size: 12.5px; }
</style>
