<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { api, type Role, type Rule } from '#lib/api/client.ts';
	import { errorText, levelLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { workspace } from '#lib/workspace.svelte.ts';
	import Dialog from './Dialog.svelte';

	/** Ohne id gelten die Regeln für alles, was keine eigenen hat. */
	let { id = '', title, onclose }: { id?: string; title: string; onclose: () => void } = $props();
	const node = untrack(() => id);
	const levels = ['none', 'read', 'edit', 'manage'] as const;

	let roles = $state.raw<Role[]>([]);
	let inherited = $state.raw<Record<string, string>>({});
	let chosen = $state<Record<string, string>>({});
	let error = $state('');
	let ready = $state(false);

	onMount(async () => {
		try {
			const [all, acl] = await Promise.all([api.roles(), api.rules(node)]);
			roles = all.filter((r) => !r.admin);
			inherited = Object.fromEntries(acl.inherited.map((r) => [r.roleId, r.level]));
			chosen = Object.fromEntries(acl.rules.map((r) => [r.roleId, r.level]));
			ready = true;
		} catch (e) {
			error = errorText(e);
		}
	});

	async function save() {
		if (!ready) return;
		const rules = Object.entries(chosen).filter(([, level]) => level) as [string, Rule['level']][];
		await api.setRules(node, rules.map(([roleId, level]) => ({ roleId, level })));
		workspace.notice = m.saved();
		await workspace.refreshTree();
	}
</script>

<Dialog title={m.rights_title({ title })} submit={m.save()} onsubmit={save} {onclose}>
	{#snippet children()}
		{#if error}<p class="alert" role="alert">{error}</p>{/if}
		<p class="muted">{node ? m.rights_text() : m.rights_root_text()}</p>
		<ul>
			{#each roles as r (r.id)}
				<li>
					<label for="acl-{r.id}">{r.name}</label>
					<select id="acl-{r.id}" bind:value={() => chosen[r.id] ?? '', (v) => (chosen[r.id] = v)}>
						<option value="">{node ? m.rights_inherited({ level: levelLabel(inherited[r.id] ?? 'none') }) : levelLabel('none')}</option>
						{#each levels as l (l)}{#if node || l !== 'none'}<option value={l}>{levelLabel(l)}</option>{/if}{/each}
					</select>
				</li>
			{/each}
		</ul>
	{/snippet}
</Dialog>

<style>
	li { display: grid; grid-template-columns: minmax(0, 1fr) 210px; align-items: center; gap: 10px; padding: 4px 0; border-top: 1px solid var(--line); }
	label { margin: 0; color: var(--text); font-size: 14px; overflow-wrap: anywhere; }
</style>
