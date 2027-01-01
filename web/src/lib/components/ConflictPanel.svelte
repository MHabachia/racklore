<script lang="ts">
	import { api, type Conflicts } from '#lib/api/client.ts';
	import { conflictCount } from '#lib/conflicts.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import ConflictList from './ConflictList.svelte';

	/** Konflikte mit der Möglichkeit, einzelne als gewollt zu markieren. Ohne entry die des ganzen Bestands. */
	let { conflicts, entry = '', onchanged }: { conflicts: Conflicts; entry?: string; onchanged: () => Promise<void> } = $props();
	const uid = $props.id();
	let gone = $state.raw<Conflicts | null>(null);

	async function attempt(action: () => Promise<void>) {
		try {
			await action();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	const show = async () => void (gone = await api.conflicts(entry, true));
	const change = (action: Promise<void>) =>
		attempt(async () => {
			await action;
			await onchanged();
			if (gone) await show();
		});
</script>

{#if conflictCount(conflicts)}
	<ConflictList {conflicts} self={entry} label={m.conflict_dismiss()} onpick={(key) => change(api.dismissConflict(key))} />
{/if}
{#if conflicts.hidden}
	<p class="gone"><span class="muted">{m.conflicts_dismissed({ count: conflicts.hidden })}</span>
		<button class="quiet" aria-expanded={!!gone} aria-controls={uid} onclick={() => (gone ? (gone = null) : attempt(show))}>{gone ? m.conflicts_dismissed_hide() : m.conflicts_dismissed_show()}</button></p>
	<div id={uid}>{#if gone}<ConflictList conflicts={gone} self={entry} label={m.conflict_restore()} onpick={(key) => change(api.restoreConflict(key))} />{/if}</div>
{/if}

<style>
	.gone { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 14px; }
	.gone button { margin-left: auto; }
</style>
