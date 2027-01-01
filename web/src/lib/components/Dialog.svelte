<script lang="ts">
	import type { Snippet } from 'svelte';
	import { errorText, fieldErrors } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';

	interface Props {
		title: string;
		submit: string;
		danger?: boolean;
		/** Wirft bei Fehlern; der Dialog bleibt dann offen und zeigt sie an. */
		onsubmit: () => Promise<void>;
		onclose: () => void;
		children: Snippet<[Record<string, string>]>;
	}
	let { title, submit, danger = false, onsubmit, onclose, children }: Props = $props();

	const uid = $props.id();
	let busy = $state(false);
	let error = $state('');
	let fields = $state.raw<Record<string, string>>({});

	function open(el: HTMLDialogElement) {
		el.showModal();
	}

	async function handle(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		busy = true;
		error = '';
		fields = {};
		try {
			await onsubmit();
			onclose();
		} catch (e) {
			error = errorText(e);
			fields = fieldErrors(e);
		} finally {
			busy = false;
		}
	}
</script>

<dialog {@attach open} {onclose} aria-labelledby={uid}>
	<form onsubmit={handle} class="stack" novalidate>
		<h2 id={uid}>{title}</h2>
		{@render children(fields)}
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<div class="actions end">
			<button type="button" onclick={onclose}>{m.cancel()}</button>
			<button class={danger ? 'danger' : 'primary'} disabled={busy}>{submit}</button>
		</div>
	</form>
</dialog>

<style>
	dialog {
		width: min(460px, calc(100vw - 24px));
		padding: 22px;
		border: 1px solid var(--line);
		border-radius: 14px;
		background: var(--pop);
		box-shadow: var(--shadow);
		color: var(--text);
	}
	dialog::backdrop { background: var(--scrim); }
	h2 { font-size: 17px; overflow-wrap: anywhere; }
</style>
