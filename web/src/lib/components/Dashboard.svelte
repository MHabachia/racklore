<script lang="ts">
	import { onMount } from 'svelte';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { savedViews, viewHref } from '#lib/views.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Icon from './Icon.svelte';
	import ViewContent from './ViewContent.svelte';

	const views = $derived(savedViews.pinned.flatMap((id) => savedViews.byId.get(id) ?? []));
	async function attempt(action: () => Promise<unknown>) {
		try {
			await action();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}
	onMount(() => void attempt(() => savedViews.load()));
</script>

{#each views as v, i (v.id)}
	<section class="card">
		<div class="head">
			<h2><a href={viewHref(v.config, v.id)}>{v.name}</a></h2>
			<button class="icon" disabled={i === 0} onclick={() => attempt(() => savedViews.shift(v.id, -1))} aria-label={m.view_up({ name: v.name })}><Icon name="up" /></button>
			<button class="icon" disabled={i === views.length - 1} onclick={() => attempt(() => savedViews.shift(v.id, 1))} aria-label={m.view_down({ name: v.name })}><Icon name="down" /></button>
			<button class="icon" onclick={() => attempt(() => savedViews.togglePin(v.id))} aria-label="{v.name}: {m.view_unpin()}"><Icon name="close" size={13} /></button>
		</div>
		{#if v.config.display === 'map'}<p><a class="button" href={viewHref(v.config, v.id)}><Icon name="map" />{m.view_open()}</a></p>
		{:else}<div class="content"><ViewContent config={v.config} compact /></div>{/if}
	</section>
{/each}

<style>
	section { min-width: 0; }
	.head { display: flex; align-items: center; margin-bottom: 4px; }
	h2 { flex: 1; overflow-wrap: anywhere; }
	h2 a { text-decoration: none; }
	h2 a:hover { text-decoration: underline; }
	.content { max-height: 420px; overflow: auto; }
</style>
