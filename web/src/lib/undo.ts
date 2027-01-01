import type { api as Api, Cable, Entry, EntryInput, EntryType, ListedEntry, Relation, TreeNode } from './api/client.ts';
import { ApiError } from './api/client.ts';
import { toInput } from './input.ts';

/** Nimmt eine Änderung an einem Eintrag zurück. Scheitert, wenn inzwischen jemand anderes ihn geändert hat. */
export interface Step {
	title: string;
	run: () => Promise<unknown>;
}

export class ChangedMeanwhile extends Error {}

type Client<K extends keyof typeof Api> = Pick<typeof Api, K>;
type Editing = Client<'entry' | 'updateEntry'>;
type Types = ReadonlyMap<string, EntryType>;
type Children = ReadonlyMap<string, TreeNode[]>;

export const undoStatus = (api: Client<'entry' | 'setStatus'>, node: { id: string; title: string }, from: string, to: string): Step => ({
	title: node.title,
	run: async () => {
		if ((await api.entry(node.id)).status !== to) throw new ChangedMeanwhile();
		await api.setStatus(node.id, from);
	}
});

export const undoRelation = (api: Client<'createRelation'>, r: Relation, title: string): Step => ({
	title,
	run: async () => {
		try {
			await api.createRelation({ sourceId: r.sourceId, targetId: r.targetId, type: r.type, note: r.note });
		} catch (e) {
			if (!(e instanceof ApiError && e.fields.targetId === 'duplicate')) throw e; // schon wieder da: Ziel erreicht
		}
	}
});

export const undoCable = (api: Client<'createCable'>, { a, b, untagged, tagged, medium, speed, label, note }: Cable, title: string): Step => ({
	title, run: () => api.createCable({ a, b, untagged, tagged, medium, speed, label, note })
});

/** Eine inzwischen neu vergebene Reservierung bleibt stehen, sonst ginge deren Zweck verloren. */
export const undoRelease = (api: Client<'reserve' | 'networks'>, network: string, ip: string, purpose: string): Step => ({
	title: ip,
	run: async () => {
		const { networks } = await api.networks();
		if (networks.find((n) => n.entry.id === network)?.reservations.some((r) => r.ip === ip)) throw new ChangedMeanwhile();
		await api.reserve(network, ip, purpose);
	}
});

/**
 * Baut die Schritte aus dem Stand vor der Änderung. Zurück geht es von hinten nach vorn, damit der Nachbar,
 * vor den ein Knoten gehört, schon wieder an seinem Platz ist.
 */
function backwards(before: Children, ids: readonly string[], run: (node: TreeNode, following: TreeNode[]) => Promise<unknown>): Step[] {
	const wanted = new Set(ids);
	return [...before.values()].flatMap((list) =>
		list.flatMap((node, i) => (wanted.has(node.id) ? [{ title: node.title, run: () => run(node, list.slice(i + 1)) }] : [])).reverse()
	);
}
const neighbour = (nodes: TreeNode[], parentId: string, following: TreeNode[]) =>
	following.find((s) => nodes.some((n) => n.id === s.id && n.parentId === parentId))?.id ?? '';

export const undoMove = (api: Client<'move' | 'tree'>, before: Children, ids: readonly string[], target: string): Step[] =>
	backwards(before, ids, async (node, following) => {
		const { nodes } = await api.tree();
		if (nodes.find((n) => n.id === node.id)?.parentId !== target) throw new ChangedMeanwhile();
		await api.move(node.id, node.parentId, neighbour(nodes, node.parentId, following));
	});

/** Der Server hängt Wiederhergestelltes hinten an, deshalb danach zurück an die alte Stelle. */
export const undoRemove = (api: Client<'undelete' | 'move' | 'tree'>, before: Children, ids: readonly string[]): Step[] =>
	backwards(before, ids, async (node, following) => {
		await api.undelete('nodes', node.id);
		try {
			const next = following.length ? neighbour((await api.tree()).nodes, node.parentId, following) : '';
			if (next) await api.move(node.id, node.parentId, next);
		} catch (e) {
			console.error(e); // wieder da ist er, nur weiter unten
		}
	});

/** Lädt den Eintrag, ändert ihn und speichert. Ein zweiter Versuch fängt gleichzeitige Änderungen ab. change liefert null, wenn nichts zu tun ist. */
async function edit(api: Editing, types: Types, id: string, change: (entry: Entry, input: EntryInput) => EntryInput | null) {
	for (let attempt = 1; ; attempt++) {
		const entry = await api.entry(id);
		const next = change(entry, toInput(entry, types.get(entry.typeId)));
		if (!next) return;
		try {
			await api.updateEntry(id, entry.revision, next);
			return;
		} catch (e) {
			if (attempt > 1 || !(e instanceof ApiError && e.code === 'revision_conflict')) throw e;
		}
	}
}

/** Ergänzt und entfernt Schlagworte, ohne andere anzutasten. */
export async function changeTags(api: Editing, types: Types, id: string, add: readonly string[], remove: readonly string[]) {
	let done = { added: [] as string[], removed: [] as string[] };
	await edit(api, types, id, (entry, input) => {
		const added = add.filter((t) => !entry.tags.includes(t));
		const removed = remove.filter((t) => entry.tags.includes(t));
		done = { added, removed };
		return added.length || removed.length ? { ...input, tags: [...entry.tags.filter((t) => !removed.includes(t)), ...added] } : null;
	});
	return done;
}

export const undoTags = (api: Editing, types: Types, node: Pick<ListedEntry | Entry, 'id' | 'title'>, change: { added: string[]; removed: string[] }): Step => ({
	title: node.title, run: () => changeTags(api, types, node.id, change.removed, change.added)
});

export type Look = 'icon' | 'device_type';
const lookOf = (e: Entry, key: Look) => (key === 'icon' ? e.icon : (e.fields[key] ?? ''));

/** Setzt eigenes Symbol oder Geräteart und liefert den Wert davor. */
export async function changeLook(api: Editing, types: Types, id: string, key: Look, value: string, expected?: string): Promise<string> {
	let before = '';
	await edit(api, types, id, (entry, input) => {
		before = lookOf(entry, key);
		if (expected !== undefined && before !== expected) throw new ChangedMeanwhile();
		if (before === value) return null;
		return key === 'icon' ? { ...input, icon: value } : { ...input, fields: { ...input.fields, [key]: value } };
	});
	return before;
}

export const undoLook = (api: Editing, types: Types, node: { id: string; title: string }, key: Look, from: string, to: string): Step => ({
	title: node.title, run: () => changeLook(api, types, node.id, key, from, to)
});
