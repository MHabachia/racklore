<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Backups } from '#lib/api/client.ts';
	import { formatMoment, formatSize } from '#lib/format.ts';
	import { backupError, errorText } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let data = $state.raw<Backups | null>(null);
	let error = $state('');

	async function load() {
		try {
			data = await api.backups();
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}
	async function start() {
		try {
			await api.startBackup();
			await load();
		} catch (e) {
			error = errorText(e);
		}
	}
	onMount(load);
	// Eine laufende Sicherung im Blick behalten, bis sie fertig ist.
	$effect(() => {
		if (!data?.running) return;
		const timer = setTimeout(load, 1500);
		return () => clearTimeout(timer);
	});
	const last = $derived(data?.backups[0]);
	const when = (at: string) => formatMoment(at, getLocale());
</script>

{#if error}<p class="alert" role="alert">{error}</p>{/if}
{#if data}
	<div class="head">
		<p role="status">
			{#if data.running}{m.backup_running()} …
			{:else if last}{m.backup_last({ when: when(last.at) })}
			{:else}{m.backup_none()}{/if}
			<br /><span class="muted">{data.every ? m.backup_plan({ hours: data.every / 3600, keep: data.keep }) : m.backup_off()}</span>
		</p>
		<button class="primary" disabled={data.running} onclick={start}>{m.backup_now()}</button>
	</div>
	{#if data.error && !data.running}<p class="alert" role="alert">{m.backup_failed({ when: data.triedAt ? when(data.triedAt) : '–' })} {backupError(data.error)}</p>
	{:else if data.overdue && !data.running}<p class="alert" role="alert">{m.backup_overdue()}</p>{/if}
	{#if data.missing}<p class="alert">{m.backup_missing({ count: data.missing })}</p>{/if}

	{#if data.backups.length}
		<table>
			<thead><tr><th>{m.when()}</th><th>{m.backup_file()}</th><th class="num">{m.backup_size()}</th></tr></thead>
			<tbody>{#each data.backups as b (b.name)}<tr><td class="when">{when(b.at)}</td><td class="mono">{b.name}</td><td class="num">{formatSize(b.size, getLocale())}</td></tr>{/each}</tbody>
		</table>
	{/if}
	<section>
		<h2>{m.backup_good_to_know()}</h2>
		<ul>
			<li>{m.backup_dir()} <span class="mono">{data.dir}</span></li>
			{#if data.sameDevice}<li><strong>{m.backup_same_device()}</strong></li>{/if}
			<li>{m.backup_key()}</li>
			<li>{m.backup_restore()}</li>
		</ul>
	</section>
{:else if !error}<p class="muted" role="status">{m.loading()} …</p>{/if}

<style>
	.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; margin-bottom: 16px; }
	.alert { margin-bottom: 12px; }
	table { width: 100%; border-collapse: collapse; font-size: 14px; }
	th, td { padding: 8px 12px 8px 0; border-bottom: 1px solid var(--line); text-align: left; overflow-wrap: anywhere; }
	th { color: var(--muted); font-size: 13px; font-weight: 500; }
	.when { min-width: 9ch; overflow-wrap: normal; }
	.num { padding-right: 0; text-align: right; white-space: nowrap; }
	section { margin-top: 26px; }
	h2 { margin-bottom: 6px; font-size: 15px; }
	section ul { display: grid; gap: 6px; max-width: 76ch; padding-left: 18px; list-style: disc; }
</style>
