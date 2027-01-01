import type { GraphData, GraphNode, Relation, RelationType } from '#lib/api/client.ts';
import type { LayoutJob } from './layout.worker.ts';

export const relationTypes: readonly RelationType[] = ['runs_on', 'depends_on', 'reachable_via', 'connected_to', 'backs_up_to', 'documented_in'];

export interface Point { x: number; y: number }

function run(job: LayoutJob): Promise<Float64Array> {
	return new Promise((resolve, reject) => {
		const worker = new Worker(new URL('./layout.worker.ts', import.meta.url), { type: 'module' });
		worker.onmessage = (event: MessageEvent<Float64Array>) => {
			resolve(event.data);
			worker.terminate();
		};
		worker.onerror = (event) => {
			reject(new Error(event.message || 'layout worker'));
			worker.terminate();
		};
		worker.postMessage(job);
	});
}

/** Positionen für alle Einträge. Bekannte bleiben liegen, nur neue suchen sich einen Platz. */
export async function arrange(data: GraphData, known: ReadonlyMap<string, Point>): Promise<Map<string, Point>> {
	const index = new Map(data.nodes.map((n, i) => [n.id, i]));
	const edges = new Int32Array(data.relations.flatMap((r) => [index.get(r.sourceId)!, index.get(r.targetId)!]));
	const start = new Float64Array(data.nodes.length * 2).fill(NaN);
	let placed = 0;
	data.nodes.forEach((n, i) => {
		const p = known.get(n.id);
		if (!p) return;
		start[2 * i] = p.x;
		start[2 * i + 1] = p.y;
		placed++;
	});
	const pos = placed === data.nodes.length ? start : await run({ count: data.nodes.length, edges, start, pinned: placed > 0 });
	return new Map(data.nodes.map((n, i) => [n.id, { x: pos[2 * i]!, y: pos[2 * i + 1]! }]));
}

export interface GraphFilter { types: ReadonlySet<RelationType>; typeId: string; tag: string }

/** Was nach dem Filtern sichtbar bleibt. */
export function applyFilter(data: GraphData, f: GraphFilter): GraphData {
	const nodes = data.nodes.filter((n) => (!f.typeId || n.typeId === f.typeId) && (!f.tag || n.tags.includes(f.tag)));
	const ids = new Set(nodes.map((n) => n.id));
	return { ...data, nodes, relations: data.relations.filter((r) => f.types.has(r.type) && ids.has(r.sourceId) && ids.has(r.targetId)) };
}

/** Große Knoten haben viele Beziehungen; in vollen Karten sind alle kleiner, damit sie sich nicht verdecken. */
export function nodeSizes(data: GraphData): Map<string, number> {
	const degree = new Map<string, number>();
	for (const r of data.relations) for (const id of [r.sourceId, r.targetId]) degree.set(id, (degree.get(id) ?? 0) + 1);
	const scale = data.nodes.length > 250 ? 0.6 : 1;
	return new Map(data.nodes.map((n) => [n.id, scale * (8 + Math.min(8, 1.6 * Math.sqrt(degree.get(n.id) ?? 0)))]));
}

export type { GraphData, GraphNode, Relation, RelationType };
