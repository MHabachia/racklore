<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Notification, type TreeNode } from '#lib/api/client.ts';
	import NodeList from '#lib/components/NodeList.svelte';
	import { formatRelative } from '#lib/format.ts';
	import { errorText, eventLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { nodeHref, workspace } from '#lib/workspace.svelte.ts';

	let list = $state.raw<Notification[] | null>(null);
	let watched = $state.raw<TreeNode[]>([]);
	let error = $state('');

	async function load() {
		error = '';
		try {
			const [n, shelf] = await Promise.all([api.notifications(), api.shelf()]);
			list = n.notifications;
			workspace.unread = n.unread;
			watched = shelf.watched;
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);

	async function read(id = '') {
		try {
			await api.readNotifications(id);
			await load();
		} catch (e) {
			error = errorText(e);
		}
	}
</script>

<svelte:head><title>{m.notifications()} – Racklore</title></svelte:head>

<div class="page">
	<div class="head">
		<h1>{m.notifications()}</h1>
		{#if workspace.unread}<button onclick={() => read()}>{m.notifications_read_all()}</button>{/if}
	</div>
	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	{#if list?.length}
		<ul>
			{#each list as n (n.id)}
				<li class={{ unread: !n.read }}>
					{#if n.event.endsWith('.delete')}<span class="title">{n.title}</span>
					{:else}<a class="title" href={nodeHref({ id: n.nodeId, slug: n.slug, kind: n.kind })} onclick={() => !n.read && void read(n.id)}>{n.title}</a>{/if}
					<span class="muted">{eventLabel(n.event)}{#if n.actor}, {n.actor}{/if}, {formatRelative(n.createdAt, getLocale())}</span>
					{#if !n.read}<button class="quiet" onclick={() => read(n.id)}>{m.notification_read()}</button>{/if}
				</li>
			{/each}
		</ul>
	{:else if list}<p class="muted">{m.notifications_none()}</p>{/if}
	{#if watched.length}<section><h2>{m.watched()}</h2><NodeList nodes={watched} /></section>{/if}
</div>

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	.head { display: flex; align-items: center; justify-content: space-between; min-height: 32px; margin-bottom: 14px; }
	ul { border-top: 1px solid var(--line); }
	li { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 12px; min-height: 40px; padding: 5px 8px; border-bottom: 1px solid var(--line); border-left: 3px solid transparent; }
	.unread { border-left-color: var(--accent); }
	.unread .title { font-weight: 600; }
	li button { margin-left: auto; }
	section { margin-top: 30px; }
	h2 { margin-bottom: 8px; }
</style>
