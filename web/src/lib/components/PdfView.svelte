<script lang="ts">
	import { TextLayer, type PDFDocumentProxy, type RenderTask } from 'pdfjs-dist';
	import { onMount } from 'svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { openPDF } from '#lib/pdf.ts';
	import Icon from './Icon.svelte';

	let { file, version }: { file: string; version: number } = $props();

	let doc = $state.raw<PDFDocumentProxy>();
	let ratio = $state(1.414); // Seitenverhältnis der ersten Seite als Platzhalter für die übrigen
	let error = $state('');
	let zoom = $state(1);
	let width = $state(0);

	// Die Ansicht wird je Datei und Fassung neu erzeugt.
	onMount(() => {
		const task = openPDF(file, version);
		task.promise.then(
			async (d) => {
				const { width: w, height: h } = (await d.getPage(1)).getViewport({ scale: 1 });
				ratio = h / w;
				doc = d;
			}
		).catch((e: unknown) => {
			if (task.destroyed) return;
			console.error(e);
			error = e instanceof Error && e.name === 'PasswordException' ? m.pdf_password() : m.preview_failed();
		});
		return () => void task.destroy();
	});

	const pageWidth = $derived(Math.max(200, Math.min(width, 900) * zoom));

	/** Zeichnet eine Seite, solange sie in der Nähe des sichtbaren Bereichs ist, und gibt danach den Speicher frei. */
	const page = (number: number, target: number, d: PDFDocumentProxy) => (el: HTMLElement) => {
		let rendering: RenderTask | undefined;
		let text: TextLayer | undefined;
		let visible = false;
		const clear = () => {
			rendering?.cancel();
			text?.cancel();
			rendering = text = undefined;
			el.replaceChildren();
		};
		const draw = async () => {
			const p = await d.getPage(number);
			if (!visible) return;
			const scale = target / p.getViewport({ scale: 1 }).width;
			const viewport = p.getViewport({ scale });
			// Sehr große Flächen lehnen Browser ab.
			const density = Math.min(devicePixelRatio || 1, Math.sqrt(16_000_000 / (viewport.width * viewport.height)));
			const canvas = document.createElement('canvas');
			canvas.width = Math.floor(viewport.width * density);
			canvas.height = Math.floor(viewport.height * density);
			const layer = document.createElement('div');
			layer.className = 'pdf-text';
			el.style.height = `${viewport.height}px`;
			el.style.setProperty('--total-scale-factor', String(scale));
			el.replaceChildren(canvas, layer);
			rendering = p.render({ canvas, viewport, transform: [density, 0, 0, density, 0, 0] });
			text = new TextLayer({ textContentSource: p.streamTextContent(), container: layer, viewport });
			await Promise.all([rendering.promise, text.render()]);
		};
		const observer = new IntersectionObserver(
			([entry]) => {
				if (entry!.isIntersecting === visible) return;
				visible = entry!.isIntersecting;
				if (!visible) return clear();
				draw().catch((e: unknown) => {
					if (visible && !(e instanceof Error && /Cancel|Abort/.test(e.name))) console.error(e);
				});
			},
			{ rootMargin: '800px' }
		);
		observer.observe(el);
		return () => {
			visible = false;
			observer.disconnect();
			clear();
		};
	};
</script>

{#if error}
	<p class="alert" role="alert">{error}</p>
{:else}
	<div class="bar">
		<button class="icon" onclick={() => (zoom = Math.max(0.5, zoom - 0.25))} disabled={zoom <= 0.5} aria-label={m.zoom_out()}>−</button>
		<span class="muted">{Math.round(zoom * 100)} %</span>
		<button class="icon" onclick={() => (zoom = Math.min(3, zoom + 0.25))} disabled={zoom >= 3} aria-label={m.zoom_in()}><Icon name="plus" /></button>
	</div>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex (scrollbarer Bereich) -->
	<div class="pages" bind:clientWidth={width} tabindex="0" role="region" aria-label="PDF">
		{#if !doc || !width}
			<p class="muted" role="status">{m.loading()} …</p>
		{:else}
			{#each { length: doc.numPages }, i}
				<div class="sheet" role="group" aria-label={m.pdf_page({ number: i + 1, total: doc.numPages })}
					style:width="{pageWidth}px" style:height="{pageWidth * ratio}px" {@attach page(i + 1, pageWidth, doc)}></div>
			{/each}
		{/if}
	</div>
{/if}

<style>
	.bar { display: flex; align-items: center; gap: 6px; margin-bottom: 8px; }
	.pages { overflow-x: auto; }
	.sheet { position: relative; margin: 0 auto 12px; border: 1px solid var(--line); background: #fff; }
	.sheet :global(canvas) { display: block; width: 100%; height: 100%; }
	/* Unsichtbarer Text über dem Bild, damit sich PDFs markieren und vorlesen lassen. Werte aus pdf_viewer.css. */
	.sheet :global(.pdf-text) {
		position: absolute; inset: 0; overflow: clip; line-height: 1; text-align: initial; transform-origin: 0 0; color-scheme: only light;
		--min-font-size: 1; --text-scale-factor: calc(var(--total-scale-factor) * var(--min-font-size)); --min-font-size-inv: calc(1 / var(--min-font-size));
	}
	.sheet :global(.pdf-text :is(span, br)) { position: absolute; color: transparent; white-space: pre; cursor: text; transform-origin: 0 0; }
	.sheet :global(.pdf-text > :not(.markedContent)), .sheet :global(.pdf-text .markedContent span:not(.markedContent)) {
		--font-height: 0; --scale-x: 1; --rotate: 0deg;
		font-size: calc(var(--text-scale-factor) * var(--font-height));
		transform: rotate(var(--rotate)) scaleX(var(--scale-x)) scale(var(--min-font-size-inv));
	}
	.sheet :global(.pdf-text .markedContent) { display: contents; }
	.sheet :global(.pdf-text ::selection) { background: rgb(0 90 220 / 0.3); color: transparent; }
</style>
