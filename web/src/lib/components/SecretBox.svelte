<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';
	import { m } from '#lib/paraglide/messages.js';
	/** Werte, die der Server nur einmal herausgibt. */
	let { label, value, onclose }: { label: string; value: string; onclose: () => void } = $props();
	let copied = $state(false);
</script>

<div class="box stack" role="status">
	<p><strong>{label}</strong><br />{m.secret_once()}</p>
	<pre class="mono">{value}</pre>
	<div class="actions">
		<button onclick={async () => (copied = await copyText(value))}>{copied ? m.copied() : m.copy()}</button>
		<button class="quiet" onclick={onclose}>{m.secret_done()}</button>
	</div>
</div>

<style>
	.box { margin: 12px 0; padding: 12px 14px; border: 1px solid var(--line); border-left: 3px solid var(--accent); border-radius: var(--radius); background: var(--panel); }
	pre { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; user-select: all; }
</style>
