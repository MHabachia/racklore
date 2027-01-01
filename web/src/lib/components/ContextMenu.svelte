<script module lang="ts">
	import type { Point } from '#lib/graph/graph.ts';
	import type { ComponentProps } from 'svelte';
	import Icon from './Icon.svelte';

	export interface MenuItem {
		label: string;
		icon: ComponentProps<typeof Icon>['name'];
		/** Ziel eines Links; sonst wird run ausgeführt. */
		href?: string;
		run?: () => void;
		danger?: boolean;
	}
	/** at = Stelle im Fenster, an der das Menü aufgeht. */
	export interface MenuAt { at: Point; title: string; items: MenuItem[] }
</script>

<script lang="ts">
	let { at, title, items, onclose }: MenuAt & { onclose: () => void } = $props();

	let menu: HTMLUListElement;
	let place = $state.raw<Point>();
	const entries = () => [...menu.querySelectorAll<HTMLElement>('[role=menuitem]')];

	function open(el: HTMLUListElement) {
		menu = el;
		const before = document.activeElement as HTMLElement | SVGElement | null;
		const { width, height } = el.getBoundingClientRect();
		const edge = 8;
		place = { x: Math.max(edge, Math.min(at.x, innerWidth - width - edge)), y: Math.max(edge, Math.min(at.y, innerHeight - height - edge)) };
		entries()[0]?.focus({ preventScroll: true });
		return () => {
			// Nur zurück, solange der Fokus noch im Menü war. Ein geöffneter Dialog behält ihn.
			if (!document.activeElement || document.activeElement === document.body || el.contains(document.activeElement)) before?.focus({ preventScroll: true });
		};
	}
	function key(e: KeyboardEvent) {
		if (e.key === 'Escape' || e.key === 'Tab') {
			e.preventDefault();
			e.stopPropagation();
			onclose();
			return;
		}
		const list = entries();
		const now = list.indexOf(document.activeElement as HTMLElement);
		const next = { ArrowDown: (now + 1) % list.length, ArrowUp: (now - 1 + list.length) % list.length, Home: 0, End: list.length - 1 }[e.key];
		if (next === undefined) return;
		e.preventDefault();
		list[next]?.focus();
	}
	function pick(item: MenuItem) {
		onclose();
		item.run?.();
	}
</script>

<svelte:window onresize={onclose} onblur={onclose} onpointerdowncapture={(e) => { if (!menu.contains(e.target as Node)) onclose(); }} />

<ul {@attach open} role="menu" aria-label={title} tabindex="-1" style:left="{place?.x ?? at.x}px" style:top="{place?.y ?? at.y}px" onkeydown={key} oncontextmenu={(e) => e.preventDefault()}>
	<li role="presentation" class="title">{title}</li>
	{#each items as item (item.label)}
		<li role="presentation">
			{#if item.href}<a role="menuitem" tabindex="-1" href={item.href} onclick={onclose}><Icon name={item.icon} />{item.label}</a>
			{:else}<button role="menuitem" tabindex="-1" class={{ bad: item.danger }} onclick={() => pick(item)}><Icon name={item.icon} />{item.label}</button>{/if}
		</li>
	{/each}
</ul>

<style>
	ul { position: fixed; z-index: 30; width: max-content; min-width: 200px; max-width: min(300px, calc(100vw - 16px)); padding: 6px; border: 1px solid var(--line); border-radius: 10px; background: var(--pop); box-shadow: var(--shadow); outline: none; }
	.title { padding: 4px 10px 6px; color: var(--muted); font-size: 12.5px; overflow-wrap: anywhere; }
	a, button { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 34px; padding: 0 10px; justify-content: flex-start; border: 0; border-radius: var(--radius); background: transparent; color: var(--text); font-weight: 450; text-align: left; text-decoration: none; }
	:is(a, button):is(:hover, :focus-visible) { background: var(--raised); }
	.bad { color: var(--bad); }
	li > :not(.bad) > :global(svg) { color: var(--muted); }
	@media (pointer: coarse) { a, button { min-height: 44px; } }
</style>
