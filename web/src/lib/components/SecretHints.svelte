<script lang="ts">
	import type { Finding } from '#lib/api/client.ts';
	import { secretRule } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { replaceable } from '#lib/secrets.ts';

	interface Props {
		findings: Finding[];
		ondismiss: (f: Finding) => void;
		/** Nur beim Bearbeiten. */
		onreplace?: (f: Finding) => void;
		onedit?: () => void;
	}
	let { findings, ondismiss, onreplace, onedit }: Props = $props();
</script>

{#if findings.length}
	<div class="secrets" role="status">
		<p><strong>{m.secrets_title()}</strong> {m.secrets_text()}</p>
		<ul>
			{#each findings as f (f.fingerprint)}
				<li>
					<span>{m.secrets_line({ line: f.line })}: {secretRule(f.rule)}</span>
					<span class="actions">
						{#if onreplace && replaceable(f)}<button type="button" onclick={() => onreplace(f)}>{m.secrets_replace()}</button>{/if}
						<button type="button" class="quiet" onclick={() => ondismiss(f)}>{m.secrets_dismiss()}</button>
					</span>
				</li>
			{/each}
		</ul>
		{#if onedit}<p><button type="button" onclick={onedit}>{m.edit()}</button></p>{/if}
	</div>
{/if}

<style>
	.secrets { margin-bottom: 14px; padding: 8px 12px; border-radius: var(--radius); background: color-mix(in srgb, var(--warn) 10%, var(--bg)); box-shadow: inset 3px 0 var(--warn); }
	ul { margin: 6px 0; }
	li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 4px 12px; min-height: 34px; border-top: 1px solid var(--line); }
</style>
