<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, setUnauthorizedHandler } from '#lib/api/client.ts';
	import { commands, isMac, showKeys, type Command } from '#lib/commands.svelte.ts';
	import CommandPalette from '#lib/components/CommandPalette.svelte';
	import Brand from '#lib/components/Brand.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Menu from '#lib/components/Menu.svelte';
	import NodeDialogs, { type Action } from '#lib/components/NodeDialogs.svelte';
	import ShortcutHelp from '#lib/components/ShortcutHelp.svelte';
	import UploadList from '#lib/components/UploadList.svelte';
	import TreeView from '#lib/components/TreeView.svelte';
	import { errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale, locales, setLocale } from '#lib/paraglide/runtime.js';
	import { combo, typing } from '#lib/shortcuts.ts';
	import { theme } from '#lib/theme.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	let { children } = $props();

	let phase = $state<'loading' | 'ready' | 'failed'>('loading');
	let error = $state('');
	let navOpen = $state(matchMedia('(min-width: 720px)').matches);
	let overlay = $state<'palette' | 'help' | null>(null);
	let action = $state.raw<Action | null>(null);

	const selected = $derived(page.params.id ?? '');
	// Neues landet im offenen Ordner oder neben dem offenen Eintrag.
	const target = $derived.by(() => {
		const n = workspace.byId.get(selected);
		const folder = n?.kind === 'folder' ? n : workspace.byId.get(n?.parentId ?? '');
		return folder?.canEdit ? folder.id : '';
	});
	const canCreate = $derived(workspace.canEditRoot || workspace.nodes.some((n) => n.kind === 'folder' && n.canEdit));

	// Oben steht, was man täglich braucht. Der Baum bekommt den übrigen Platz.
	const daily = $derived([
		['/', m.overview()], ['/views', m.views()], ['/map', m.map()], ['/checks', m.checks()],
		...(workspace.finds.sources ? [['/found', m.found()]] : [])
	] as [string, string][]);
	const others = $derived([
		['/search', m.search()], ['/files', m.files()], ['/library', m.library()], ['/types', m.types()], ['/transfer', m.transfer()], ['/trash', m.trash()],
		...(workspace.user?.admin ? [...(workspace.finds.sources ? [] : [['/found', m.found()]]), ['/admin', m.admin()]] : [])
	] as [string, string][]);
	const places = $derived([...daily, ...others]);
	const here = (href: string) => page.url.pathname === href || (href !== '/' && page.url.pathname.startsWith(`${href}/`));
	const outages = $derived([...workspace.checks.values()].filter((c) => c.enabled && c.state === 'down').length);

	// Der Zustand bleibt erhalten: Wer den Wechsel wegen ungespeicherter Änderungen ablehnt,
	// braucht seinen Text noch und kann sich in einem anderen Tab neu anmelden.
	setUnauthorizedHandler(() => {
		void goto(`/login?next=${encodeURIComponent(page.url.pathname + page.url.search)}`, { replaceState: true });
	});

	async function start() {
		phase = 'loading';
		try {
			if (await api.setupNeeded()) {
				await goto('/setup', { replaceState: true });
				return;
			}
			workspace.reset(); // nichts vom vorherigen Benutzer übernehmen
			workspace.user = await api.me();
			await workspace.load();
			if (selected) workspace.reveal(selected);
			phase = 'ready';
		} catch (e) {
			error = errorText(e);
			phase = 'failed';
		}
	}
	onMount(start);

	let held = $state(false); // Zeiger oder Fokus liegt auf der Meldung
	async function undo() {
		held = false;
		try {
			await workspace.undo();
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	$effect(() => {
		if (!workspace.notice || held) return;
		const timer = setTimeout(() => (workspace.notice = ''), workspace.offered ? 10_000 : 5000);
		return () => clearTimeout(timer);
	});

	// Ein roter Punkt am Tab-Symbol, damit Ausfälle auch in verdeckten Tabs auffallen.
	$effect(() => {
		document.querySelector<HTMLLinkElement>('link[rel=icon][type]')!.href = outages ? '/favicon-alert.svg' : '/favicon.svg';
	});

	// Eine Abfrage je Minute genügt für Hinweise. In verdeckten Tabs ruht sie.
	$effect(() => {
		if (phase !== 'ready') return;
		const check = async () => {
			if (document.hidden) return;
			try {
				[workspace.unread] = await Promise.all([api.unread(), workspace.refreshChecks(), workspace.refreshFinds()]);
			} catch (e) {
				console.error(e); // die nächste Abfrage versucht es wieder
			}
		};
		void check();
		const timer = setInterval(check, 60_000);
		return () => clearInterval(timer);
	});

	const letters: Record<string, string> = { '/': 'g o', '/search': '/', '/views': 'g v', '/map': 'g m', '/checks': 'g c', '/found': 'g n', '/files': 'g f', '/library': 'g l', '/types': 'g t', '/trash': 'g p', '/admin': 'g a' };
	const placeIcons: Record<string, string> = { '/': 'home', '/search': 'search', '/views': 'sheet', '/map': 'map', '/checks': 'pulse', '/found': 'radar', '/files': 'file', '/library': 'guide', '/types': 'container', '/transfer': 'swap', '/trash': 'archive', '/admin': 'host' };
	const available = $derived<Command[]>([
		...commands.page,
		...(canCreate
			? [
					{ id: 'new-entry', label: m.palette_new_entry(), icon: 'plus', keys: 'n', run: () => (action = { kind: 'entry', parentId: target }) },
					{ id: 'new-folder', label: m.palette_new_folder(), icon: 'folder', keys: 'N', run: () => (action = { kind: 'folder', parentId: target }) }
				]
			: []),
		...(workspace.undoable.length ? [{ id: 'undo', label: m.undo_last(), icon: 'undo', run: undo }] : []),
		...places.map(([href, label]) => ({ id: href, label, icon: placeIcons[href]!, keys: letters[href], run: () => void goto(href) })),
		{ id: 'plan', label: m.plan(), icon: 'cable', keys: 'g w', run: () => void goto('/map/plan') },
		{ id: 'handbook', label: m.handbook(), icon: 'guide', run: () => void goto('/print/handbook') },
		{ id: 'boot', label: m.boot(), icon: 'power', run: () => void goto('/boot-order') },
		{ id: 'notifications', label: m.notifications(), icon: 'bell', keys: 'g h', run: () => void goto('/notifications') },
		{ id: 'account', label: m.account(), icon: 'star', run: () => void goto('/account') },
		{ id: 'about', label: m.about(), icon: 'container', run: () => void goto('/about') },
		{ id: 'tree', label: m.palette_tree(), icon: 'folder', keys: 'b', run: focusTree },
		{ id: 'nav', label: m.nav_toggle(), icon: 'menu', keys: '[', run: () => (navOpen = !navOpen) },
		...(workspace.user?.admin ? [{ id: 'steps', label: m.steps_title(), icon: 'check', run: firstSteps }] : []),
		{ id: 'theme', label: theme.light ? m.theme_switch_dark() : m.theme_switch_light(), icon: theme.light ? 'moon' : 'sun', run: () => theme.toggle() },
		{ id: 'help', label: m.shortcuts(), icon: 'more', keys: '?', run: () => (overlay = 'help') }
	] as Command[]);

	async function firstSteps() {
		try {
			await workspace.showSteps(true);
			await goto('/');
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	function focusTree() {
		navOpen = true;
		requestAnimationFrame(() => document.querySelector<HTMLElement>('[role=treeitem][tabindex="0"]')?.focus());
	}

	let pending = ''; // erste Taste einer Folge wie "g m"
	let pendingTimer: ReturnType<typeof setTimeout> | undefined;
	function keydown(event: KeyboardEvent) {
		if (phase !== 'ready' || event.repeat || event.isComposing || event.defaultPrevented) return;
		const key = combo(event, isMac);
		if (key === 'mod+k') {
			event.preventDefault();
			if (!document.querySelector('dialog[open]')) overlay = 'palette';
			return;
		}
		if (!key || key.startsWith('mod+') || !commands.single || typing(event.target)) return;
		const sequence = pending ? `${pending} ${key}` : key;
		pending = '';
		clearTimeout(pendingTimer);
		const command = available.find((c) => c.keys === sequence);
		if (command) {
			event.preventDefault();
			command.run();
		} else if (key === 'g' && sequence === 'g') {
			pending = key;
			pendingTimer = setTimeout(() => (pending = ''), 1200);
		}
	}

	async function logout() {
		try {
			await api.logout();
			workspace.reset();
			await goto('/login');
		} catch (e) {
			workspace.notice = errorText(e);
		}
	}

	function closeOnSmall() {
		if (!matchMedia('(min-width: 720px)').matches) navOpen = false;
	}
</script>

<svelte:window onkeydown={keydown} />
<a class="skip" href="#main">{m.skip()}</a>
<div class={['shell', { 'nav-open': navOpen }]}>
	<header>
		<button class="icon" onclick={() => (navOpen = !navOpen)} aria-label={m.nav_toggle()} aria-expanded={navOpen} aria-controls="nav"><Icon name="menu" /></button>
		<a class="home" href="/"><Brand /></a>
		{#if phase === 'ready'}
			<button class="find" onclick={() => (overlay = 'palette')} aria-haspopup="dialog"><Icon name="search" /><span>{m.palette_button()}</span><kbd>{showKeys('mod+k')}</kbd></button>
		{/if}
		{#if workspace.user}
			<a class="button icon bell" href="/notifications" aria-label={workspace.unread ? m.notifications_unread({ count: workspace.unread }) : m.notifications()}><Icon name="bell" size={18} />{#if workspace.unread}<span>{workspace.unread > 99 ? '99+' : workspace.unread}</span>{/if}</a>
			<Menu label="{workspace.user.displayName}: {m.user_menu()}">
				{#snippet trigger()}<span class="avatar" data-initial={[...workspace.user!.displayName][0]?.toUpperCase()}></span><span class="user">{workspace.user!.displayName}</span><Icon name="down" size={12} />{/snippet}
				{#snippet children()}
					<li><a href="/account"><Icon name="user" />{m.account()}</a></li>
					<li><button onclick={() => theme.toggle()}><Icon name={theme.light ? 'moon' : 'sun'} />{theme.light ? m.theme_dark() : m.theme_light()}</button></li>
					<li class="language"><label for="language">{m.language()}</label>
						<select id="language" value={getLocale()} onchange={(e) => setLocale(e.currentTarget.value as (typeof locales)[number])}>
							{#each locales as l (l)}<option value={l}>{l === 'de' ? 'Deutsch' : 'English'}</option>{/each}
						</select></li>
					<li><a href="/about"><Icon name="container" />{m.about()}</a></li>
					<li class="line"><button onclick={logout}><Icon name="logout" />{m.logout()}</button></li>
				{/snippet}
			</Menu>
		{/if}
	</header>

	{#if phase === 'loading'}
		<p class="wait muted" role="status">{m.loading()} …</p>
	{:else if phase === 'failed'}
		<div class="wait stack"><p class="alert" role="alert">{error}</p><button onclick={start}>{m.retry()}</button></div>
	{:else}
		<nav id="nav" hidden={!navOpen}>
			<ul class="places">
				{#each daily as [href, label] (href)}
					<li><a {href} aria-current={here(href) ? 'page' : undefined} onclick={closeOnSmall}><Icon name={placeIcons[href]!} size={18} />{label}
						{#if href === '/checks' && outages}<span class="outages" title={m.outages({ count: outages })}><span class="visually-hidden">{m.outages({ count: outages })}</span><span aria-hidden="true">{outages}</span></span>{/if}
						{#if href === '/found' && workspace.finds.open}<span class="open" title={m.found_open({ count: workspace.finds.open })}><span class="visually-hidden">{m.found_open({ count: workspace.finds.open })}</span><span aria-hidden="true">{workspace.finds.open > 999 ? '999+' : workspace.finds.open}</span></span>{/if}</a></li>
				{/each}
			</ul>
			<div class="tree-head">
				<h2>{m.entries()}</h2>
				{#if canCreate}
					<button class="icon" onclick={() => (action = { kind: 'folder', parentId: target })} aria-label={m.new_folder()} title={m.new_folder()}><Icon name="folder-plus" size={18} /></button>
					<button class="create" onclick={() => (action = { kind: 'entry', parentId: target })}><Icon name="plus" size={14} />{m.entry()}</button>
				{/if}
			</div>
			<div class="scroll"><TreeView {selected} onnavigate={closeOnSmall} /></div>
			<div class="foot">
				<Menu up align="start" block>
					{#snippet trigger()}<Icon name="more" size={18} />{m.nav_more()}{/snippet}
					{#snippet children()}
						{#each others as [href, label] (href)}
							<li class={{ line: href === '/admin' }}><a {href} aria-current={here(href) ? 'page' : undefined} onclick={closeOnSmall}><Icon name={placeIcons[href]!} />{label}</a></li>
						{/each}
					{/snippet}
				</Menu>
			</div>
		</nav>
		<main id="main" tabindex="-1">{@render children()}</main>
	{/if}
</div>

{#if action}
	{#key action}<NodeDialogs {action} onclose={() => (action = null)} />{/key}
{/if}
{#if overlay === 'palette'}<CommandPalette commands={available} onclose={() => { if (overlay === 'palette') overlay = null; }} />
{:else if overlay === 'help'}<ShortcutHelp list={available} onclose={() => (overlay = null)} />{/if}
<UploadList />
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="notice" onpointerenter={() => (held = true)} onpointerleave={() => (held = false)} onfocusin={() => (held = true)} onfocusout={() => (held = false)}>
	<p role="status" class={{ shown: workspace.notice }}>{workspace.notice}</p>
	{#if workspace.offered}<button onclick={undo}>{m.undo()}</button>{/if}
</div>

<style>
	.skip { position: absolute; left: 8px; top: -60px; z-index: 30; padding: 8px 12px; background: var(--tape); color: var(--tape-ink); }
	.skip:focus { top: 8px; }
	.shell { display: grid; grid-template: var(--top) minmax(0, 1fr) / minmax(0, 1fr); height: 100%; }
	.shell.nav-open { grid-template-columns: 280px minmax(0, 1fr); }
	header { grid-column: 1 / -1; display: flex; align-items: center; gap: 6px; padding: 0 14px 0 12px; }
	.home { padding: 4px 6px; border-radius: 8px; text-decoration: none; }
	/* Die Suche beginnt bündig mit dem Inhalt rechts neben der Navigation. */
	.find { flex: 0 1 460px; justify-content: flex-start; margin: 0 auto 0 86px; background: var(--panel); color: var(--muted); font-weight: 400; }
	.find span { flex: 1; overflow: hidden; text-align: left; text-overflow: ellipsis; }
	.avatar { display: grid; place-items: center; width: 24px; height: 24px; margin-left: -5px; border-radius: 50%; background: color-mix(in srgb, var(--accent) 22%, transparent); font-size: 12px; font-weight: 600; }
	.avatar::before { content: attr(data-initial) / ''; }
	.user { max-width: 160px; overflow: hidden; text-overflow: ellipsis; }
	.language { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 4px 4px 10px; }
	.language label { margin: 0; color: var(--text); font-size: 13.5px; }
	.language select { width: auto; }
	.bell { position: relative; }
	.bell span { position: absolute; top: -1px; right: -3px; min-width: 17px; padding: 0 4px; border-radius: 9px; background: var(--tape); color: var(--tape-ink); font-size: 11px; font-weight: 650; line-height: 17px; text-align: center; }
	.wait { grid-column: 1 / -1; align-self: center; justify-self: center; max-width: 420px; padding: 16px; }
	nav { display: flex; flex-direction: column; min-height: 0; background: var(--side); }
	nav[hidden] { display: none; }
	.places { display: grid; gap: 2px; padding: 6px 10px; }
	.places a { display: flex; align-items: center; gap: 11px; height: 36px; padding: 0 10px; border-radius: var(--radius); color: var(--muted); font-weight: 500; text-decoration: none; }
	.places a:hover { background: color-mix(in srgb, var(--select) 55%, transparent); color: var(--text); }
	.places a[aria-current] { background: var(--select); color: var(--text); }
	.places a[aria-current] > :global(svg) { color: var(--accent); }
	.outages, .open { margin-left: auto; min-width: 20px; padding: 0 6px; border-radius: 10px; background: color-mix(in srgb, var(--bad) 20%, transparent); color: var(--bad); font-size: 12px; font-weight: 600; line-height: 20px; text-align: center; }
	.open { background: var(--raised); color: var(--text); }
	.tree-head { display: flex; align-items: center; gap: 2px; min-height: 34px; margin-top: 14px; padding: 0 12px 0 20px; }
	.tree-head h2 { flex: 1; color: var(--muted); font-size: 13px; font-weight: 500; }
	.create { background: var(--select); min-height: 30px; padding: 0 11px 0 9px; }
	.scroll { flex: 1; overflow-y: auto; }
	.foot { padding: 6px 10px 10px; }
	main { min-width: 0; min-height: 0; overflow: auto; border-radius: 14px 0 0 0; background: var(--bg); container: main / inline-size; }
	.shell:not(.nav-open) main { border-radius: 0; }
	main:focus { outline: none; }
	.notice { position: fixed; right: 16px; bottom: 16px; z-index: 20; display: flex; align-items: center; max-width: min(460px, calc(100vw - 32px)); border-radius: 10px; }
	.notice:has(.shown) { background: var(--pop); box-shadow: var(--shadow); }
	.notice .shown { padding: 11px 16px; overflow-wrap: anywhere; }
	.notice button { flex: none; margin-right: 8px; }
	@media (width < 720px) {
		.shell.nav-open { grid-template-columns: minmax(0, 1fr); }
		nav { position: fixed; inset: var(--top) auto 0 0; z-index: 10; width: min(300px, 86vw); box-shadow: 0 0 0 100vmax var(--scrim); clip-path: inset(0 -100vmax 0 0); }
		main { border-radius: 0; }
		.user, .find kbd { display: none; }
		/* Nur unsichtbar, denn der Text ist der Name des Knopfs. */
		.find span { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); }
		.find { flex: none; width: 34px; margin: 0 0 0 auto; padding: 0; background: none; color: var(--text); }
	}
</style>
