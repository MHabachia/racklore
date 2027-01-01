<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { uploads } from '#lib/uploads.svelte.ts';
	import Icon from './Icon.svelte';
</script>

{#if uploads.list.length}
	<section aria-label={m.uploads()}>
		<ul>
			{#each uploads.list as u (u.id)}
				<li>
					<span class="name">{u.name}</span>
					<button class="icon" onclick={() => uploads.dismiss(u.id)} aria-label={m.close()} disabled={u.state === 'waiting' || u.state === 'running'}><Icon name="close" size={12} /></button>
					{#if u.state === 'waiting'}<span class="muted">{m.upload_waiting()}</span>
					{:else if u.state === 'running'}<progress value={u.share} aria-label={u.name}></progress>
					{:else if u.state === 'failed'}<span class="problem" role="alert">{u.error}</span>
					{:else}
						<span class="muted" role="status">
							{#if u.result?.unchanged}{m.upload_unchanged()}
							{:else if u.result?.duplicates.length}{m.upload_same()} <a href="/files/{u.result.duplicates[0]!.id}">{u.result.duplicates[0]!.name}</a>
							{:else}{m.upload_done()}{/if}
						</span>
					{/if}
				</li>
			{/each}
		</ul>
	</section>
{/if}

<style>
	section { position: fixed; right: 16px; bottom: 64px; z-index: 19; width: min(340px, calc(100vw - 32px)); max-height: 40vh; overflow-y: auto; border: 1px solid var(--line); border-radius: 12px; background: var(--pop); box-shadow: var(--shadow); }
	li { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 0 8px; padding: 6px 6px 8px 12px; font-size: 13px; }
	li + li { border-top: 1px solid var(--line); }
	.name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
	.icon { width: 24px; min-height: 24px; }
	progress { width: 100%; height: 4px; accent-color: var(--accent); }
	.muted, .problem, progress { grid-column: 1 / -1; }
</style>
