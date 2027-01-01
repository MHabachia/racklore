<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { api, type ShareLink } from '#lib/api/client.ts';
	import { dayFromNow, endOfDay, formatMoment } from '#lib/format.ts';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Dialog from './Dialog.svelte';
	import SecretBox from './SecretBox.svelte';

	let { id, title, onclose }: { id: string; title: string; onclose: () => void } = $props();
	const node = untrack(() => id);
	let links = $state.raw<ShareLink[]>([]);
	let expires = $state(dayFromNow(30));
	let created = $state('');
	let error = $state('');
	let open = $state(true);

	async function attempt(action: () => Promise<void>) {
		error = '';
		try {
			await action();
		} catch (e) {
			error = errorText(e);
		}
	}
	const load = async () => void (links = await api.shareLinks(node));
	onMount(() => void attempt(load));

	async function create() {
		const link = await api.createShareLink(node, endOfDay(expires));
		created = `${location.origin}/s/${link.token}`;
		await load();
		open = false; // der Link muss lesbar bleiben, bis man ihn kopiert hat
	}
</script>

{#if open}
	<Dialog title={m.share_title({ title })} submit={m.share_create()} onsubmit={create} onclose={() => !created && onclose()}>
		{#snippet children(errors)}
			<p class="muted">{m.share_text()}</p>
			<div>
				<label for="share-expires">{m.expires()}</label>
				<input id="share-expires" type="date" bind:value={expires} min={dayFromNow(0)} max={dayFromNow(365)} required aria-invalid={!!errors.expiresAt} />
				{#if errors.expiresAt}<p class="problem">{errors.expiresAt}</p>{/if}
			</div>
			{#if error}<p class="alert" role="alert">{error}</p>{/if}
			{#if links.length}
				<div>
					<h3>{m.share_active()}</h3>
					<ul>
						{#each links as l (l.id)}
							<li><span>{m.share_until({ when: formatMoment(l.expiresAt, getLocale()), who: l.createdBy })}</span>
								<button type="button" onclick={() => attempt(async () => { await api.removeShareLink(l.id); await load(); })}>{m.share_end()}</button></li>
						{/each}
					</ul>
				</div>
			{/if}
		{/snippet}
	</Dialog>
{:else}
	<div class="done"><SecretBox label={m.share_ready()} value={created} {onclose} /></div>
{/if}

<style>
	h3 { font-size: 13px; }
	li { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 4px 0; border-bottom: 1px solid var(--line); }
	.done { position: fixed; right: 16px; bottom: 16px; z-index: 20; width: min(440px, calc(100vw - 32px)); }
</style>
