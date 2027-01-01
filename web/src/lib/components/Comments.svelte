<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { api, type Comment } from '#lib/api/client.ts';
	import { formatRelative } from '#lib/format.ts';
	import { errorText, fieldErrors } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Prose from './Prose.svelte';

	let { id, canManage }: { id: string; canManage: boolean } = $props();
	const node = untrack(() => id);
	let comments = $state.raw<Comment[]>([]);
	let text = $state('');
	let editing = $state('');
	let edited = $state('');
	let error = $state('');
	let busy = $state(false);

	async function attempt(action: () => Promise<unknown>) {
		busy = true;
		error = '';
		try {
			await action();
			comments = await api.comments(node);
		} catch (e) {
			error = fieldErrors(e).body ?? errorText(e);
		} finally {
			busy = false;
		}
	}
	onMount(() => void attempt(async () => {}));

	const add = (event: SubmitEvent) => {
		event.preventDefault();
		void attempt(async () => {
			await api.saveComment(node, '', text);
			text = '';
		});
	};
	const change = (event: SubmitEvent) => {
		event.preventDefault();
		void attempt(async () => {
			await api.saveComment(node, editing, edited);
			editing = '';
		});
	};
</script>

<section aria-labelledby="comments-title">
	<h2 id="comments-title">{comments.length ? m.comments_count({ count: comments.length }) : m.comments()}</h2>
	{#each comments as c (c.id)}
		<article>
			<header>
				<strong>{c.author || m.deleted_account()}</strong>
				<time class="muted" datetime={c.createdAt}>{formatRelative(c.createdAt, getLocale())}{#if c.editedAt}, {m.comment_edited()}{/if}</time>
				<span class="tools">
					{#if c.own}<button class="quiet" onclick={() => { editing = c.id; edited = c.body; }}>{m.edit()}</button>{/if}
					{#if c.own || canManage}<button class="quiet" disabled={busy} onclick={() => confirm(m.comment_delete_confirm()) && attempt(() => api.removeComment(c.id))}>{m.delete()}</button>{/if}
				</span>
			</header>
			{#if editing === c.id}
				<form class="stack" onsubmit={change}>
					<textarea rows="4" bind:value={edited} aria-label={m.comment()} maxlength="10000"></textarea>
					<div class="actions"><button class="primary" disabled={busy || !edited.trim()}>{m.save()}</button><button type="button" onclick={() => (editing = '')}>{m.cancel()}</button></div>
				</form>
			{:else}<Prose html={c.html} />{/if}
		</article>
	{/each}
	{#if error}<p class="alert" role="alert">{error}</p>{/if}
	<form class="stack" onsubmit={add}>
		<div><label for="comment-new">{m.comment_new()}</label><textarea id="comment-new" rows="3" bind:value={text} maxlength="10000"></textarea></div>
		<div><button disabled={busy || !text.trim()}>{m.comment_send()}</button></div>
	</form>
</section>

<style>
	section { max-width: 76ch; margin-top: 32px; }
	h2 { margin-bottom: 10px; }
	article { margin-bottom: 14px; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
	header { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; min-height: 30px; }
	.tools { margin-left: auto; }
	article :global(.prose) { font-size: 14px; }
	textarea { resize: vertical; }
</style>
