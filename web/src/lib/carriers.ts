import type { Relation, TreeNode } from './api/client.ts';

export interface Guest {
	node: TreeNode;
	/** Alles, was darauf läuft, auch über mehrere Stufen. */
	inner: TreeNode[];
}
export interface Carrier {
	node: TreeNode;
	guests: Guest[];
	troubled: boolean;
}

/**
 * Ordnet Einträge nach „läuft auf“ ihren Trägern zu. Auffälliges steht jeweils vorn, sonst zählt die Reihenfolge des Baums.
 * Ein Eintrag mit mehreren Trägern erscheint bei jedem. Kreise ohne Anfang haben keinen Träger und fehlen hier.
 */
export function carriers(nodes: TreeNode[], relations: Pick<Relation, 'type' | 'sourceId' | 'targetId'>[], troubled: (n: TreeNode) => boolean): Carrier[] {
	const byId = new Map(nodes.map((n) => [n.id, n]));
	const order = new Map(nodes.map((n, i) => [n.id, i]));
	const on = new Map<string, TreeNode[]>();
	const carried = new Set<string>();
	for (const r of relations) {
		const guest = byId.get(r.sourceId);
		if (r.type !== 'runs_on' || !guest || !byId.has(r.targetId)) continue;
		carried.add(guest.id);
		const list = on.get(r.targetId);
		if (list) list.push(guest);
		else on.set(r.targetId, [guest]);
	}
	const sorted = (list: TreeNode[]) => [...list].sort((a, b) => Number(troubled(b)) - Number(troubled(a)) || order.get(a.id)! - order.get(b.id)!);
	const below = (id: string, seen: Set<string>): TreeNode[] =>
		(on.get(id) ?? []).flatMap((n) => {
			if (seen.has(n.id)) return [];
			seen.add(n.id);
			return [n, ...below(n.id, seen)];
		});
	return nodes
		.filter((n) => on.has(n.id) && !carried.has(n.id))
		.map((node) => {
			const guests = sorted(on.get(node.id)!).map((g) => ({ node: g, inner: sorted(below(g.id, new Set([node.id, g.id]))) }));
			const hurt = (g: Guest) => troubled(g.node) || g.inner.some(troubled);
			guests.sort((a, b) => Number(hurt(b)) - Number(hurt(a)));
			return { node, guests, troubled: troubled(node) || guests.some(hurt) };
		})
		.sort((a, b) => Number(b.troubled) - Number(a.troubled));
}
