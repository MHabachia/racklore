<script lang="ts">
	import type { Snippet } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { droppedFiles, hasFiles } from '#lib/transfer.ts';

	interface Props {
		enabled: boolean;
		onfiles: (files: File[]) => void;
		children: Snippet<[() => void]>;
		multiple?: boolean;
	}
	/** children erhält eine Funktion, die den Dateidialog öffnet: Ziehen darf nie der einzige Weg sein. */
	let { enabled, onfiles, children, multiple = true }: Props = $props();
	let picker: HTMLInputElement;
	let depth = $state(0); // dragleave feuert auch beim Wechsel zwischen Kindelementen

	const relevant = (e: DragEvent) => enabled && hasFiles(e.dataTransfer);
	function drop(event: DragEvent) {
		if (!relevant(event)) return;
		event.preventDefault();
		depth = 0;
		const files = droppedFiles(event.dataTransfer);
		if (files.length) onfiles(multiple ? files : files.slice(0, 1));
	}
</script>

<div class={['zone', { over: depth > 0 }]} role="presentation"
	ondragenter={(e) => { if (relevant(e)) { e.preventDefault(); depth++; } }}
	ondragover={(e) => { if (relevant(e)) e.preventDefault(); }}
	ondragleave={(e) => { if (relevant(e)) depth = Math.max(0, depth - 1); }}
	ondrop={drop}>
	{@render children(() => picker.click())}
	{#if depth}<p class="hint">{m.upload_drop()}</p>{/if}
	<input type="file" {multiple} hidden bind:this={picker} onchange={() => { if (picker.files?.length) onfiles([...picker.files]); picker.value = ''; }} />
</div>

<style>
	.zone { position: relative; }
	.over { outline: 2px dashed var(--accent); outline-offset: 4px; }
	.hint { position: sticky; bottom: 12px; width: fit-content; margin: 12px auto 0; padding: 6px 14px; border-radius: 1px; background: var(--tape); color: var(--tape-ink); font-weight: 600; pointer-events: none; }
</style>
