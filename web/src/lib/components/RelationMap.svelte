<script lang="ts">
	import Graph from 'graphology';
	import Sigma from 'sigma';
	import { extremityArrow, layerFill, layerPlain, pathCurved, pathLine, sdfCircle, sdfDiamond, sdfSquare } from 'sigma/rendering';
	import { nodeSizes, relationTypes, type GraphData, type GraphNode, type Point, type RelationType } from '#lib/graph/graph.ts';
	import { ICON_MIN_RADIUS, iconScale, outline, type Palette } from '#lib/graph/export.ts';
	import { typeIcons } from '#lib/icons.ts';
	import { relationLabel } from '#lib/messages.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { theme } from '#lib/theme.svelte.ts';
	import { workspace } from '#lib/workspace.svelte.ts';

	interface Props {
		data: GraphData;
		positions: Map<string, Point>;
		selected: string;
		/** Beziehung, die gerade ausgewählt ist. */
		relation: string;
		/** Hervorgehobene Einträge; alle anderen treten zurück. null = nichts hervorheben. */
		focus: ReadonlySet<string> | null;
		connecting: boolean;
		onselect: (id: string) => void;
		onrelation: (id: string) => void;
		onmoved: () => void;
		onfailed: () => void;
	}
	let { data, positions, selected, relation, focus, connecting, onselect, onrelation, onmoved, onfailed }: Props = $props();

	let sigma: Sigma | null = null;
	let graph = new Graph({ multi: true, type: 'directed' });

	export function palette(): Palette {
		const style = getComputedStyle(document.documentElement);
		const css = (name: string) => style.getPropertyValue(name).trim();
		const status: Record<string, string> = { active: css('--ok'), planned: css('--info'), maintenance: css('--warn'), offline: css('--bad') };
		return {
			background: css('--bg'),
			text: css('--text'),
			node: (n) => status[n.status] ?? css('--off'),
			shape: (n) => ({ doc: 'square', custom: 'diamond', infra: 'circle' }) [workspace.typeById.get(n.typeId)?.category ?? 'infra'] as ReturnType<Palette['shape']>,
			icon: (n) => workspace.icon(n),
			relation: Object.fromEntries(relationTypes.map((t) => [t, css(`--rel-${t}`)])) as Record<RelationType, string>
		};
	}

	export function fit() {
		void sigma?.getCamera().animate({ x: 0.5, y: 0.5, ratio: 1, angle: 0 }, { duration: 250 });
	}
	export function zoom(by: number) {
		const camera = sigma?.getCamera();
		if (camera) void camera.animate({ ratio: camera.ratio * by }, { duration: 150 });
	}
	/** Holt einen Eintrag in die Mitte. */
	export function reveal(id: string) {
		const shown = sigma?.getNodeDisplayData(id);
		if (shown) void sigma!.getCamera().animate({ x: shown.x, y: shown.y, ratio: Math.min(sigma!.getCamera().ratio, 0.5) }, { duration: 250 });
	}

	const shapes = new Map<string, { stroke: Path2D; dots: Path2D }>();
	function shapeOf(name: string) {
		let s = shapes.get(name);
		if (!s) {
			const { stroke, dots } = outline(typeIcons[name] ?? typeIcons.note!);
			shapes.set(name, (s = { stroke: new Path2D(stroke), dots: new Path2D(dots) }));
		}
		return s;
	}
	function drawIcons(renderer: Sigma, canvas: HTMLCanvasElement, color: string) {
		const { width, height } = renderer.getDimensions();
		const ratio = devicePixelRatio;
		const [w, h] = [Math.round(width * ratio), Math.round(height * ratio)];
		if (canvas.width !== w || canvas.height !== h) [canvas.width, canvas.height] = [w, h];
		const ctx = canvas.getContext('2d')!;
		ctx.setTransform(1, 0, 0, 1, 0, 0);
		ctx.clearRect(0, 0, w, h);
		ctx.strokeStyle = ctx.fillStyle = color;
		ctx.lineWidth = 1.8;
		ctx.lineCap = ctx.lineJoin = 'round';
		graph.forEachNode((id, a) => {
			const shown = renderer.getNodeDisplayData(id);
			if (!shown) return;
			const radius = renderer.scaleSize(shown.size);
			if (radius < ICON_MIN_RADIUS) return;
			const { x, y } = renderer.framedGraphToViewport(shown);
			if (x < -radius || y < -radius || x > width + radius || y > height + radius) return;
			const side = radius * iconScale(a.shape as ReturnType<Palette['shape']>);
			const { stroke, dots } = shapeOf(a.icon as string);
			const k = (ratio * side) / 20;
			ctx.setTransform(k, 0, 0, k, ratio * (x - side / 2), ratio * (y - side / 2));
			ctx.globalAlpha = a.opacity as number;
			ctx.stroke(stroke);
			ctx.fill(dots);
		});
	}

	function build(container: HTMLElement) {
		// Abhängig nur von Daten und Farben; Auswahl und Hervorhebung ändern unten bloß Attribute.
		void theme.light;
		const colors = palette();
		const sizes = nodeSizes(data);
		graph = new Graph({ multi: true, type: 'directed' });
		for (const n of data.nodes) {
			const p = positions.get(n.id) ?? { x: 0, y: 0 };
			graph.addNode(n.id, { x: p.x, y: p.y, size: sizes.get(n.id), color: colors.node(n), shape: colors.shape(n), icon: colors.icon(n), label: n.title, opacity: 1, show: 'auto', plate: 'hidden' });
		}
		for (const r of data.relations)
			graph.addEdgeWithKey(r.id, r.sourceId, r.targetId, { size: 1.6, color: colors.relation[r.type], label: relationLabel(r.type), opacity: 1, show: 'hidden', head: r.type === 'connected_to' ? 'none' : 'arrow' });

		let renderer: Sigma;
		try {
			renderer = new Sigma(graph, container, {
				primitives: {
					nodes: { shapes: [sdfCircle(), sdfSquare(), sdfDiamond()], layers: [layerFill()] },
					edges: { paths: [pathLine(), pathCurved()], extremities: [extremityArrow({ lengthRatio: 5, widthRatio: 4 })], layers: [layerPlain()] }
				},
				styles: {
					nodes: {
						x: { attribute: 'x' }, y: { attribute: 'y' }, size: { attribute: 'size' }, color: { attribute: 'color' }, shape: { attribute: 'shape' }, opacity: { attribute: 'opacity' },
						label: { attribute: 'label' }, labelColor: colors.text, labelFont: 'IBM Plex Sans Variable, sans-serif', labelSize: 12.5,
						labelVisibility: { whenState: 'isHovered', then: 'visible', else: { attribute: 'show' } },
						backdropVisibility: { whenState: 'isHovered', then: 'visible', else: { attribute: 'plate' } },
						backdropColor: colors.background, backdropBorderColor: colors.text, backdropBorderWidth: 1, backdropPadding: 5, backdropShadowBlur: 0,
						depth: { whenState: 'isHovered', then: 'topNodes', else: 'nodes' }, cursor: 'pointer'
					},
					edges: {
						size: { whenState: 'isHovered', then: 3, else: { attribute: 'size' } }, color: { attribute: 'color' }, opacity: { attribute: 'opacity' },
						path: 'straight', parallelPath: 'curved', head: { attribute: 'head' },
						label: { attribute: 'label' }, labelColor: colors.text, labelSize: 11, labelBackgroundColor: colors.background, labelBackgroundPadding: 2,
						labelVisibility: { whenState: 'isHovered', then: 'visible', else: { attribute: 'show' } },
						depth: { whenState: 'isHovered', then: 'topEdges', else: 'edges' }, cursor: 'pointer'
					}
				},
				settings: { enableNodeDrag: true, enableEdgeEvents: true, renderEdgeLabels: true, enableCameraRotation: false, autoRescale: 'once', itemSizesReference: 'screen', stagePadding: 50, minCameraRatio: 0.02, maxCameraRatio: 4, labelRenderedSizeThreshold: 5 }
			});
		} catch (e) {
			console.error(e); // etwa ohne WebGL; die Seite zeigt dann die Liste
			onfailed();
			return;
		}
		// Sigma zeichnet Formen, keine Symbole. Sie liegen auf einer eigenen Fläche darüber, die keine Klicks annimmt.
		const overlay = document.createElement('canvas');
		overlay.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;pointer-events:none';
		container.append(overlay);
		const draw = () => drawIcons(renderer, overlay, colors.background);
		renderer.on('afterRender', draw);
		draw();
		renderer.on('clickNode', ({ node }) => onselect(node));
		renderer.on('clickEdge', ({ edge }) => onrelation(edge));
		renderer.on('clickStage', () => onselect(''));
		renderer.on('nodeDragEnd', ({ allDraggedNodes }) => {
			for (const id of allDraggedNodes) positions.set(id, { x: graph.getNodeAttribute(id, 'x') as number, y: graph.getNodeAttribute(id, 'y') as number });
			onmoved();
		});
		sigma = renderer;
		mark();
		return () => {
			sigma = null;
			renderer.kill();
			overlay.remove();
		};
	}

	function mark() {
		const near = new Set(selected && graph.hasNode(selected) ? [selected, ...graph.neighbors(selected)] : []);
		// Die Auswertung hebt ihre Einträge hervor, sonst die Auswahl ihre Nachbarn.
		const lit = focus ?? (near.size ? near : null);
		graph.updateEachNodeAttributes((id, a) => ({
			...a,
			opacity: !lit || lit.has(id) || near.has(id) ? 1 : 0.2,
			show: near.has(id) || focus?.has(id) ? 'visible' : lit ? 'hidden' : 'auto',
			plate: id === selected ? 'visible' : 'hidden'
		}), { attributes: ['opacity', 'show', 'plate'] });
		graph.updateEachEdgeAttributes((id, a, source, target) => {
			const own = !!selected && (source === selected || target === selected);
			const chosen = id === relation;
			return {
				...a,
				size: chosen ? 4 : own ? 2.4 : 1.6,
				opacity: chosen || own || !lit || (focus?.has(source) && focus.has(target)) ? 1 : 0.1,
				show: chosen || (own && near.size <= 12) ? 'visible' : 'hidden' // mehr Beschriftungen lägen übereinander
			};
		}, { attributes: ['size', 'opacity', 'show'] });
	}
	$effect(() => {
		void [selected, relation, focus];
		if (sigma) mark();
	});
</script>

<div class={['map', { connecting }]} {@attach build} role="img" aria-label={m.map_label()}></div>

<style>
	.map { position: absolute; inset: 0; overflow: hidden; }
	.map.connecting { outline: 2px solid var(--accent); outline-offset: -2px; }
</style>
