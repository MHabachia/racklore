<script lang="ts">
	// Symbolauswahl mit Suche. Als Optionsfelder, damit die Pfeiltasten von selbst funktionieren.
	import { typeIcons } from '#lib/icons.ts';
	import { iconLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import TypeIcon from './TypeIcon.svelte';

	interface Props {
		value: string;
		label: string;
		/** Gesetzt, wenn sich auch „kein eigenes Symbol“ wählen lässt: das Symbol, das dann gilt. Leer, wenn es je Eintrag verschieden ist. */
		fallback?: string;
	}
	let { value = $bindable(), label, fallback }: Props = $props();
	const uid = $props.id();
	let query = $state('');
	const names = $derived(Object.keys(typeIcons).filter((key) => `${iconLabel(key)} ${key}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())));
</script>

<fieldset>
	<legend class="visually-hidden">{label}</legend>
	<input type="search" bind:value={query} aria-label={m.icon_search()} placeholder={m.icon_search()} maxlength="40"
		onkeydown={(e) => { if (e.key === 'Enter') e.preventDefault(); }} />
	{#if fallback !== undefined}
		<label class="fallback"><input type="radio" name="{uid}-icon" value="" bind:group={value} />{#if fallback}<TypeIcon name={fallback} size={20} />{/if}{m.icon_default()}</label>
	{/if}
	<div class="icons">
		{#each names as key (key)}
			<label class="one" title={iconLabel(key)}>
				<input class="visually-hidden" type="radio" name="{uid}-icon" value={key} bind:group={value} aria-label={iconLabel(key)} />
				<TypeIcon name={key} size={20} />
			</label>
		{/each}
	</div>
	{#if !names.length}<p class="muted" role="status">{m.icon_none()}</p>{/if}
</fieldset>

<style>
	fieldset { display: grid; gap: 8px; min-width: 0; margin: 0; padding: 0; border: 0; }
	.icons { display: grid; grid-template-columns: repeat(auto-fill, 38px); gap: 4px; max-height: 232px; overflow-y: auto; }
	label { margin: 0; color: var(--text); cursor: pointer; }
	.one { position: relative; display: grid; place-items: center; width: 38px; height: 38px; border: 1px solid var(--line); border-radius: var(--radius); }
	.one:hover { background: var(--raised); }
	.one:has(:checked) { border-color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
	.one:has(:focus-visible) { outline: 2px solid var(--accent); outline-offset: -2px; }
	.fallback { display: flex; align-items: center; gap: 8px; font-size: 14px; }
	.fallback input { width: 16px; min-height: 16px; accent-color: var(--accent); }
</style>
