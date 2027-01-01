<script lang="ts">
	import { onMount } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';

	interface Schema { $ref?: string; type?: string | string[]; format?: string; description?: string; enum?: unknown[]; items?: Schema; properties?: Record<string, Schema>; required?: string[]; additionalProperties?: Schema | boolean }
	interface Operation {
		operationId: string; summary?: string; tags?: string[];
		parameters?: { name: string; in: string; required?: boolean; description?: string; schema?: Schema }[];
		requestBody?: { content: Record<string, { schema?: Schema }> };
		responses: Record<string, { description?: string; content?: Record<string, { schema?: Schema }> }>;
	}
	interface Spec { info: { version: string }; paths: Record<string, Record<string, Operation>>; components: { schemas: Record<string, Schema> } }

	let spec = $state.raw<Spec | null>(null);
	let failed = $state(false);
	let query = $state('');

	onMount(async () => {
		try {
			const res = await fetch('/api/v1/openapi.json');
			if (!res.ok) throw new Error(String(res.status));
			spec = (await res.json()) as Spec;
		} catch (e) {
			console.error(e);
			failed = true;
		}
	});

	const groups = $derived.by(() => {
		const out = new Map<string, { method: string; path: string; op: Operation }[]>();
		const q = query.trim().toLowerCase();
		for (const [path, ops] of Object.entries(spec?.paths ?? {})) {
			for (const [method, op] of Object.entries(ops)) {
				if (q && !`${method} ${path} ${op.summary ?? ''}`.toLowerCase().includes(q)) continue;
				const tag = op.tags?.[0] ?? '';
				out.set(tag, [...(out.get(tag) ?? []), { method: method.toUpperCase(), path, op }]);
			}
		}
		return [...out].sort(([a], [b]) => a.localeCompare(b));
	});

	const follow = (s: Schema | undefined): Schema | undefined => (s?.$ref ? spec?.components.schemas[s.$ref.split('/').at(-1)!] : s);
	/** Kurzschreibweise des Typs; verschachtelte Objekte bis zur zweiten Ebene. */
	function shape(s: Schema | undefined, depth = 0): string {
		const x = follow(s);
		if (!x) return '';
		const pad = '  '.repeat(depth);
		if (x.items) return `${shape(x.items, depth)}[]`;
		if (x.properties) {
			if (depth > 1) return '{ … }';
			const rows = Object.entries(x.properties).filter(([k]) => k !== '$schema')
				.map(([k, v]) => `${pad}  ${k}${x.required?.includes(k) ? '' : '?'}: ${shape(v, depth + 1)}${v.description ? `  // ${v.description}` : ''}`);
			return `{\n${rows.join('\n')}\n${pad}}`;
		}
		if (x.enum) return x.enum.map((e) => JSON.stringify(e)).join(' | ');
		return [x.type].flat().join(' | ') + (x.format ? ` (${x.format})` : '');
	}
	const body = (content?: Record<string, { schema?: Schema }>) => Object.values(content ?? {})[0]?.schema;
</script>

<svelte:head><title>{m.api_docs()} – Racklore</title></svelte:head>

<div class="page">
	<h1>{m.api_docs()}</h1>
	<p class="muted intro">{m.api_docs_text()} <a href="/api/v1/openapi.json">openapi.json</a></p>
	{#if failed}<p class="alert" role="alert">{m.error_internal()}</p>
	{:else if spec}
		<pre class="mono sample">curl -H "Authorization: Bearer rlk_…" {location.origin}/api/v1/tree</pre>
		<input type="search" bind:value={query} aria-label={m.search()} placeholder={m.search()} />
		{#each groups as [tag, ops] (tag)}
			<section>
				<h2>{tag}</h2>
				{#each ops as { method, path, op } (method + path)}
					<details>
						<summary><strong class="mono">{method}</strong> <span class="mono">{path}</span> <span class="muted">{op.summary}</span></summary>
						{#if op.parameters?.length}
							<h3>{m.api_params()}</h3>
							<ul>{#each op.parameters as p (p.in + p.name)}<li><code>{p.name}</code> <span class="muted">{p.in}{p.required ? '' : ', optional'}, {shape(p.schema)}{p.description ? ` – ${p.description}` : ''}</span></li>{/each}</ul>
						{/if}
						{#if op.requestBody}<h3>{m.api_request()}</h3><pre class="mono">{shape(body(op.requestBody.content))}</pre>{/if}
						{#each Object.entries(op.responses).filter(([code]) => code < '300') as [code, r] (code)}
							<h3>{m.api_response({ code })}</h3>{#if body(r.content)}<pre class="mono">{shape(body(r.content))}</pre>{/if}
						{/each}
						<p class="muted">{m.api_errors()} {Object.keys(op.responses).filter((c) => c >= '300').join(', ')}</p>
					</details>
				{/each}
			</section>
		{/each}
	{:else}<p class="muted" role="status">{m.loading()} …</p>{/if}
</div>

<style>
	.page { max-width: 1080px; margin-inline: auto; padding: 24px 32px 48px; }
	h1 { margin-bottom: 6px; }
	.intro { max-width: 70ch; }
	.intro a { color: var(--accent); }
	h2 { margin: 24px 0 6px; }
	h3 { margin: 10px 0 4px; font-size: 13px; }
	details { padding: 7px 4px; border-top: 1px solid var(--line); }
	summary { cursor: pointer; overflow-wrap: anywhere; }
	summary strong { display: inline-block; min-width: 58px; color: var(--info); }
	pre { margin: 0; padding: 8px 10px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow-x: auto; }
	.sample { margin: 12px 0; }
</style>
