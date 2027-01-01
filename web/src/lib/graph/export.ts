import type { GraphData, GraphNode, Point, RelationType } from './graph.ts';
import { nodeSizes } from './graph.ts';
import { typeIcons, type Glyph } from '../icons.ts';

export interface Palette {
	background: string;
	text: string;
	node: (n: GraphNode) => string;
	shape: (n: GraphNode) => 'circle' | 'square' | 'diamond';
	icon: (n: GraphNode) => string;
	relation: Record<RelationType, string>;
}

/** Ein Symbol im Knoten braucht Platz; darunter bliebe nur ein Fleck. */
export const ICON_MIN_RADIUS = 7;
/** Kantenlänge des Symbols im Verhältnis zum Radius, damit es auch in Kreis und Raute hineinpasst. */
export const iconScale = (shape: ReturnType<Palette['shape']>) => (shape === 'diamond' ? 0.95 : 1.25);

const dot = ([x, y]: [number, number]) => `M${x - 1} ${y}a1 1 0 1 0 2 0a1 1 0 1 0-2 0z`;
/** Umrisse und Punkte eines Symbols als Pfade. Die getönte Fläche entfällt, auf dem farbigen Knoten wäre sie nicht zu sehen. */
export const outline = (g: Glyph) => ({ stroke: (g.fill ?? '') + (g.line ?? ''), dots: (g.dots ?? []).map(dot).join('') });

const MARGIN = 60;
const escape = (s: string) => s.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`).replace(/[\x00-\x08\x0b\x0c\x0e-\x1f]/g, '');
const n1 = (n: number) => String(Math.round(n * 10) / 10);

/** Zeichnet die Karte als eigenständiges SVG. Die y-Achse zeigt in der Karte nach oben, im SVG nach unten. */
export function toSvg(data: GraphData, positions: ReadonlyMap<string, Point>, p: Palette, legend: Record<RelationType, string>): { svg: string; width: number; height: number } {
	const at = (id: string) => positions.get(id) ?? { x: 0, y: 0 };
	const points = data.nodes.map((n) => at(n.id));
	const min = { x: Math.min(...points.map((q) => q.x)), y: Math.min(...points.map((q) => q.y)) };
	const max = { x: Math.max(...points.map((q) => q.x)), y: Math.max(...points.map((q) => q.y)) };
	const used = (Object.keys(legend) as RelationType[]).filter((t) => data.relations.some((r) => r.type === t));
	const labelSpace = Math.max(0, ...data.nodes.map((n) => n.title.length)) * 7;
	const width = Math.ceil(Math.max(max.x - min.x + 2 * MARGIN + labelSpace, 260));
	const top = MARGIN + used.length * 18;
	const height = Math.ceil(max.y - min.y + top + MARGIN);
	const x = (q: Point) => q.x - min.x + MARGIN;
	const y = (q: Point) => max.y - q.y + top;
	const sizes = nodeSizes(data);

	const out = [
		`<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" font-family="Arial, Helvetica, sans-serif" font-size="12">`,
		`<rect width="100%" height="100%" fill="${p.background}"/>`,
		'<defs>',
		...used.map((t) => `<marker id="${t}" viewBox="0 0 8 8" refX="8" refY="4" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0 8 4 0 8z" fill="${p.relation[t]}"/></marker>`),
		'</defs>'
	];
	used.forEach((t, i) =>
		out.push(`<path d="M16 ${20 + i * 18}h24" stroke="${p.relation[t]}" stroke-width="2"/><text x="48" y="${24 + i * 18}" fill="${p.text}">${escape(legend[t])}</text>`)
	);
	for (const r of data.relations) {
		const a = at(r.sourceId);
		const b = at(r.targetId);
		const length = Math.hypot(b.x - a.x, b.y - a.y) || 1;
		const stop = Math.min(0.9, ((sizes.get(r.targetId) ?? 6) + 2) / length); // Pfeilspitze am Rand statt unter dem Knoten
		const end = { x: b.x - (b.x - a.x) * stop, y: b.y - (b.y - a.y) * stop };
		const arrow = r.type === 'connected_to' ? '' : ` marker-end="url(#${r.type})"`;
		out.push(`<path d="M${n1(x(a))} ${n1(y(a))}L${n1(x(end))} ${n1(y(end))}" stroke="${p.relation[r.type]}" stroke-width="1.4"${arrow}/>`);
	}
	for (const node of data.nodes) {
		const q = at(node.id);
		const s = sizes.get(node.id)!;
		const [cx, cy] = [x(q), y(q)];
		const fill = p.node(node);
		const shape = p.shape(node);
		if (shape === 'circle') out.push(`<circle cx="${n1(cx)}" cy="${n1(cy)}" r="${n1(s)}" fill="${fill}"/>`);
		else if (shape === 'square') out.push(`<rect x="${n1(cx - s * 0.88)}" y="${n1(cy - s * 0.88)}" width="${n1(s * 1.76)}" height="${n1(s * 1.76)}" fill="${fill}"/>`);
		else out.push(`<path d="M${n1(cx)} ${n1(cy - s)}l${n1(s)} ${n1(s)}l${n1(-s)} ${n1(s)}l${n1(-s)} ${n1(-s)}z" fill="${fill}"/>`);
		const glyph = typeIcons[p.icon(node)];
		if (glyph && s >= ICON_MIN_RADIUS) {
			const side = s * iconScale(shape);
			const { stroke, dots } = outline(glyph);
			out.push(`<g transform="translate(${n1(cx - side / 2)} ${n1(cy - side / 2)}) scale(${(side / 20).toFixed(3)})" stroke="${p.background}" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" fill="none"><path d="${stroke}"/>${dots && `<path d="${dots}" fill="${p.background}" stroke="none"/>`}</g>`);
		}
		out.push(`<text x="${n1(cx + s + 4)}" y="${n1(cy + 4)}" fill="${p.text}" stroke="${p.background}" stroke-width="3" paint-order="stroke">${escape(node.title)}</text>`);
	}
	out.push('</svg>');
	return { svg: out.join('\n'), width, height };
}

export async function toPng({ svg, width, height }: { svg: string; width: number; height: number }): Promise<Blob> {
	const image = new Image();
	image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
	await image.decode();
	// Browser begrenzen die Fläche; 8192 Pixel je Seite gehen überall.
	const scale = Math.min(2, 8192 / width, 8192 / height);
	const canvas = document.createElement('canvas');
	canvas.width = Math.round(width * scale);
	canvas.height = Math.round(height * scale);
	canvas.getContext('2d')!.drawImage(image, 0, 0, canvas.width, canvas.height);
	return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('png'))), 'image/png'));
}

export function download(blob: Blob, name: string) {
	const url = URL.createObjectURL(blob);
	const a = document.createElement('a');
	a.href = url;
	a.download = name;
	a.click();
	setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
