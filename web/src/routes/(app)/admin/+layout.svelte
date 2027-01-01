<script lang="ts">
	import { page } from '$app/state';
	import NotFound from '#lib/components/NotFound.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	let { children } = $props();
	const tabs = [['/admin', m.users()], ['/admin/roles', m.roles()], ['/admin/sources', m.sources()], ['/admin/webhooks', m.webhooks()], ['/admin/backups', m.backups()], ['/admin/audit', m.audit()]] as const;
</script>

<svelte:head><title>{m.admin()} – Racklore</title></svelte:head>

{#if workspace.user?.admin}
	<div class="page">
		<h1>{m.admin()}</h1>
		<nav aria-label={m.admin()}>
			{#each tabs as [href, label] (href)}<a {href} aria-current={page.url.pathname === href ? 'page' : undefined}>{label}</a>{/each}
		</nav>
		{@render children()}
	</div>
{:else}<NotFound />{/if}

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 12px; }
	nav { display: flex; flex-wrap: wrap; margin-bottom: 18px; border-bottom: 1px solid var(--line); }
	a { padding: 7px 14px; border-bottom: 2px solid transparent; color: var(--muted); text-decoration: none; }
	a:hover { color: var(--text); }
	a[aria-current] { border-color: var(--accent); color: var(--text); font-weight: 500; }
</style>
