<script lang="ts">
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	const kinds = [['/map', m.relations()], ['/map/plan', m.plan()]] as const;
</script>

<nav aria-label={m.plan_kinds()}>
	{#each kinds as [href, label] (href)}<a {href} aria-current={page.url.pathname === href ? 'page' : undefined}>{label}</a>{/each}
</nav>

<style>
	nav { display: flex; flex: none; padding: 2px; border-radius: var(--radius); background: var(--panel); }
	a { min-height: 30px; padding: 4px 12px; border-radius: 6px; color: var(--muted); font-size: 13.5px; font-weight: 500; text-decoration: none; }
	a:hover { color: var(--text); }
	a[aria-current] { background: var(--raised); color: var(--text); }
</style>
