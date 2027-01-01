import type { TreeNode } from './api/client.ts';

export interface Row {
	node: TreeNode;
	level: number;
	index: number;
	siblings: number;
	hasChildren: boolean;
	expanded: boolean;
}

/** Kinder je Elternknoten in Anzeigereihenfolge; '' ist die oberste Ebene. */
export function childrenByParent(nodes: TreeNode[]): Map<string, TreeNode[]> {
	const map = new Map<string, TreeNode[]>();
	for (const n of nodes) {
		const list = map.get(n.parentId);
		if (list) list.push(n);
		else map.set(n.parentId, [n]);
	}
	return map;
}

export function visibleRows(children: Map<string, TreeNode[]>, expanded: ReadonlySet<string>): Row[] {
	const rows: Row[] = [];
	const visit = (parent: string, level: number) => {
		const list = children.get(parent) ?? [];
		list.forEach((node, index) => {
			const hasChildren = children.has(node.id);
			const open = hasChildren && expanded.has(node.id);
			rows.push({ node, level, index, siblings: list.length, hasChildren, expanded: open });
			if (open) visit(node.id, level + 1);
		});
	};
	visit('', 1);
	return rows;
}

/** Vorfahren von außen nach innen, ohne den Knoten selbst. */
export function ancestors(byId: Map<string, TreeNode>, id: string): TreeNode[] {
	const out: TreeNode[] = [];
	let current = byId.get(byId.get(id)?.parentId ?? '');
	while (current && !out.includes(current)) {
		out.unshift(current);
		current = byId.get(current.parentId);
	}
	return out;
}

export function descendantCount(children: Map<string, TreeNode[]>, id: string): number {
	return (children.get(id) ?? []).reduce((sum, n) => sum + 1 + descendantCount(children, n.id), 0);
}

export interface FolderOption {
	id: string;
	title: string;
	level: number;
}

/** Bearbeitbare Zielordner; ein Ordner kann nicht in sich selbst oder seine Unterordner. */
export function folderOptions(children: Map<string, TreeNode[]>, exclude = '', readable = false): FolderOption[] {
	const out: FolderOption[] = [];
	const visit = (parent: string, level: number) => {
		for (const n of children.get(parent) ?? []) {
			if (n.kind !== 'folder' || n.id === exclude) continue;
			if (readable || n.canEdit) out.push({ id: n.id, title: n.title, level });
			visit(n.id, level + 1);
		}
	};
	visit('', 0);
	return out;
}
