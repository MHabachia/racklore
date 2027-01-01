<script lang="ts">
	import type { Snippet } from 'svelte';
	interface Props {
		trigger: Snippet;
		children: Snippet;
		/** Nur nötig, wenn der Auslöser keinen sichtbaren Text hat. */
		label?: string;
		/** Öffnet nach oben, für Auslöser am unteren Rand. */
		up?: boolean;
		align?: 'start' | 'end';
		block?: boolean;
		/** Begrenzt die Höhe, für lange Listen. */
		tall?: boolean;
	}
	let { trigger, children, label, up = false, align = 'end', block = false, tall = false }: Props = $props();
	let details = $state<HTMLDetailsElement>();

	function close() {
		if (details) details.open = false;
	}
</script>

<svelte:window onclick={(e) => { if (details?.open && !details.contains(e.target as Node)) close(); }}
	onkeydown={(e) => { if (e.key === 'Escape' && details?.open) { close(); details.querySelector('summary')?.focus(); } }} />

<details class={{ block }} bind:this={details}>
	<summary class={['button', 'quiet']} aria-label={label} title={label}>{@render trigger()}</summary>
	<!-- Ein Klick auf einen Befehl schließt das Menü, ein Klick auf ein Auswahlfeld nicht. -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
	<ul class={[align, { up, tall }]} onclick={(e) => { if ((e.target as Element).closest('a, button')) close(); }}>{@render children()}</ul>
</details>

<style>
	details { position: relative; }
	summary { list-style: none; }
	summary::-webkit-details-marker { display: none; }
	details[open] > summary { background: var(--raised); }
	.block summary { width: 100%; justify-content: flex-start; padding-inline: 10px; }
	ul { position: absolute; top: calc(100% + 6px); z-index: 12; min-width: 220px; padding: 6px; border: 1px solid var(--line); border-radius: 10px; background: var(--pop); box-shadow: var(--shadow); }
	.tall { max-height: min(60vh, 460px); overflow-y: auto; }
	.end { right: 0; }
	.start { left: 0; }
	.up { top: auto; bottom: calc(100% + 6px); }
	ul :global(li > :is(a, button)) { display: flex; gap: 10px; width: 100%; min-height: 34px; padding: 0 10px; justify-content: flex-start; background: transparent; font-weight: 450; text-decoration: none; }
	ul :global(li > :is(a, button):hover), ul :global(li > a[aria-current]) { background: var(--raised); }
	ul :global(li.line) { margin-top: 6px; padding-top: 6px; border-top: 1px solid var(--line); }
	ul :global(li > :is(a, button) > svg) { color: var(--muted); }
	ul :global(li > .bad) { color: var(--bad); }
</style>
