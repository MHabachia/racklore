<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	let { value }: { value: string } = $props();
	const label = $derived(m.copy_value({ value }));
	const copy = async () => void (workspace.notice = (await copyText(value)) ? m.copied() : m.copy_failed());
</script>

<button class="icon" onclick={copy} aria-label={label} title={label}><Icon name="copy" size={14} /></button>

<style>
	button { width: 26px; min-height: 24px; color: var(--muted); }
</style>
