<script lang="ts">
	import { errorText } from '#lib/messages.ts';
	import { allowLine } from '#lib/outbound.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import CopyButton from './CopyButton.svelte';

	/** Erklärt, wie ein gesperrtes Netz freigegeben wird. Nur für die Verwaltung, denn die Zeile nennt freigegebene Netze. */
	let { addresses }: { addresses: string[] } = $props();
	const RESTART = 'docker compose up -d';
	const suggestion = $derived(workspace.steps && allowLine(workspace.steps.outboundAllow, addresses));

	// Ohne die bisherigen Freigaben würde die Zeile sie beim Übernehmen löschen.
	$effect(() => {
		if (workspace.user?.admin && !workspace.steps) workspace.refreshSteps().catch((e) => (workspace.notice = errorText(e)));
	});
</script>

{#if suggestion}
	<div class="allow">
		<p>{m.allow_file()}</p>
		<p class="line"><code>{suggestion.line}</code><CopyButton value={suggestion.line} /></p>
		<p class="muted">{suggestion.example ? m.allow_example() : m.allow_guess()}</p>
		<p>{m.allow_restart()}</p>
		<p class="line"><code>{RESTART}</code><CopyButton value={RESTART} /></p>
		<p class="muted">{m.allow_elsewhere()}</p>
	</div>
{/if}

<style>
	.allow { display: grid; gap: 4px; margin-top: 8px; padding: 10px 12px; border-radius: var(--radius); background: var(--bg); font-size: 13.5px; }
	.line { display: flex; align-items: center; gap: 6px; }
	code { min-width: 0; overflow-wrap: anywhere; user-select: all; }
</style>
