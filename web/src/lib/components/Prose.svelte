<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';
	import { renderDiagram } from '#lib/diagram.ts';
	import { diagramImage } from '#lib/editor/nodes.ts';
	import { highlight } from '#lib/highlight.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { theme } from '#lib/theme.svelte.ts';

	/** html muss vom Server bereinigt sein, siehe internal/content. */
	let { html }: { html: string } = $props();

	function enhance(root: HTMLElement) {
		// Der Text neben dem Kästchen ist sein Name, Markdown verbindet beide aber nicht.
		for (const box of root.querySelectorAll<HTMLInputElement>('li > input[type=checkbox]')) box.ariaLabel = box.parentElement!.textContent.trim().split('\n')[0]!;
		for (const code of root.querySelectorAll<HTMLElement>('pre > code')) {
			const pre = code.parentElement!;
			const source = code.textContent.replace(/\n$/, '');
			const language = /language-(\S+)/.exec(code.className)?.[1] ?? '';
			const box = document.createElement('div');
			box.className = 'code-block';
			pre.replaceWith(box);
			box.append(pre);
			pre.tabIndex = 0; // lange Zeilen müssen auch mit der Tastatur erreichbar sein

			const colored = highlight(source, language);
			if (colored !== null) code.innerHTML = colored; // highlight.js maskiert den Quelltext
			if (language) box.dataset.language = language;

			const copy = document.createElement('button');
			copy.type = 'button';
			copy.className = 'copy';
			copy.textContent = m.copy();
			copy.addEventListener('click', async () => {
				copy.textContent = (await copyText(source)) ? m.copied() : m.copy_failed();
				setTimeout(() => (copy.textContent = m.copy()), 2000);
			});
			box.append(copy);

			if (language === 'mermaid') {
				renderDiagram(source, !theme.light).then(
					(image) => {
						const figure = document.createElement('figure');
						figure.className = 'diagram';
						figure.append(diagramImage(image));
						const details = document.createElement('details');
						const summary = document.createElement('summary');
						summary.textContent = m.diagram_source();
						box.replaceWith(figure);
						details.append(summary, box);
						figure.append(details);
					},
					() => {
						const note = document.createElement('p');
						note.className = 'problem';
						note.textContent = m.diagram_error();
						box.append(note);
					}
				);
			}
		}
	}
</script>

{#key [html, theme.light]}<div class="prose" {@attach enhance}>{@html html}</div>{/key}
