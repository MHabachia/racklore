<script lang="ts">
	import { diffLines, hunks } from '#lib/diff.ts';
	import { m } from '#lib/paraglide/messages.js';
	let { before, after, label }: { before: string; after: string; label: string } = $props();
	const parts = $derived(hunks(diffLines(before, after)));
	const names = { '+': m.diff_added(), '-': m.diff_removed(), ' ': '' };
</script>

<section>
	<h3>{label}</h3>
	{#if parts.length === 0}
		<p class="muted">{m.diff_none()}</p>
	{:else}
		<div class="diff mono">
			{#each parts as part, i (i)}
				{#if part.skipped}<p class="skipped muted">{m.diff_skipped({ count: part.skipped })}</p>{/if}
				{#each part.lines as line, j (j)}
					<p class={{ added: line.op === '+', removed: line.op === '-' }}><span class="visually-hidden">{names[line.op]}</span><span class="op" aria-hidden="true">{line.op}</span>{line.text || ' '}</p>
				{/each}
			{/each}
		</div>
	{/if}
</section>

<style>
	h3 { margin-bottom: 4px; font-size: 13px; color: var(--muted); font-weight: 500; }
	.diff { border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); font-size: 12.5px; }
	p { padding: 1px 8px 1px 22px; white-space: pre-wrap; overflow-wrap: anywhere; }
	section > p { padding: 0; }
	.op { display: inline-block; width: 14px; margin-left: -14px; }
	.added { background: color-mix(in srgb, var(--ok) 18%, transparent); }
	.removed { background: color-mix(in srgb, var(--bad) 18%, transparent); }
	.skipped { padding-block: 3px; border-block: 1px solid var(--line); font-family: var(--sans); }
</style>
