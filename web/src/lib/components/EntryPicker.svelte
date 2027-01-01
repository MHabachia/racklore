<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { ancestors } from '#lib/tree.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import type { TreeNode } from '#lib/api/client.ts';
	import TypeIcon from './TypeIcon.svelte';

	interface Props {
		value: string;
		label: string;
		error?: string;
		filter?: (n: TreeNode) => boolean;
	}
	let { value = $bindable(), label, error = '', filter = () => true }: Props = $props();
	const uid = $props.id();
	// svelte-ignore state_referenced_locally
	let text = $state(workspace.byId.get(value)?.title ?? '');
	let open = $state(false);
	let active = $state(0);

	const matches = $derived.by(() => {
		const words = text.toLowerCase().split(/\s+/).filter(Boolean);
		const found: TreeNode[] = [];
		for (const n of workspace.nodes) {
			if (n.kind !== 'entry' || !filter(n)) continue;
			const title = n.title.toLowerCase();
			if (words.every((w) => title.includes(w)) && found.push(n) === 8) break;
		}
		return found;
	});
	const path = (n: TreeNode) => ancestors(workspace.byId, n.id).map((a) => a.title).join(' / ');

	function choose(n: TreeNode) {
		value = n.id;
		text = n.title;
		open = false;
	}
	function typed() {
		value = '';
		open = true;
		active = 0;
	}
	function keydown(event: KeyboardEvent) {
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			event.preventDefault();
			if (open) active = (active + (event.key === 'ArrowDown' ? 1 : -1) + matches.length) % Math.max(1, matches.length);
			open = true;
		} else if (event.key === 'Enter' && open && matches[active]) {
			event.preventDefault();
			choose(matches[active]!);
		} else if (event.key === 'Escape' && open) {
			event.preventDefault(); // sonst schlösse sich der ganze Dialog
			open = false;
		}
	}
</script>

<div class="picker">
	<label for={uid}>{label}</label>
	<input
		id={uid} bind:value={text} oninput={typed} onkeydown={keydown} onfocus={() => (open = !value)} onblur={() => (open = false)}
		role="combobox" aria-expanded={open} aria-controls="{uid}-list" aria-autocomplete="list" autocomplete="off" aria-invalid={!!error}
		aria-activedescendant={open && matches[active] ? `${uid}-${active}` : undefined} placeholder={m.picker_hint()} maxlength="200"
	/>
	{#if open}
		<ul id="{uid}-list" role="listbox" aria-label={label}>
			{#each matches as n, i (n.id)}
				<!-- mousedown statt click, weil das Feld sonst vorher den Fokus verliert und die Liste schließt -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li id="{uid}-{i}" role="option" aria-selected={i === active} onmousedown={(e) => { e.preventDefault(); choose(n); }}>
					<TypeIcon name={workspace.icon(n)} /><span>{n.title}</span><small class="muted">{path(n)}</small>
				</li>
			{:else}<li class="muted none">{m.picker_none()}</li>{/each}
		</ul>
	{/if}
	{#if error}<p class="problem">{error}</p>{/if}
</div>

<style>
	.picker { position: relative; }
	ul { position: absolute; inset: 100% 0 auto; z-index: 5; margin-top: 2px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--pop); }
	li { display: flex; align-items: center; gap: 8px; min-height: 30px; padding: 2px 8px; cursor: pointer; }
	li[aria-selected='true'], li[role='option']:hover { background: var(--raised); }
	li small { margin-left: auto; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.none { cursor: default; }
</style>
