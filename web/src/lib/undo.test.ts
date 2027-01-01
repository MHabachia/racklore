import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ApiError, type api, type Entry, type EntryInput, type EntryType, type TreeNode } from './api/client.ts';
import { childrenByParent } from './tree.ts';
import { changeLook, changeTags, ChangedMeanwhile, undoLook, undoMove, undoRelation, undoRemove, undoStatus, undoTags } from './undo.ts';

type Api = typeof api;
const node = (id: string, parentId = '') => ({ id, parentId, title: id }) as TreeNode;

/** Baum im Speicher, der wie der Server verschiebt. */
function tree(...nodes: TreeNode[]) {
	let list = nodes;
	const move: Api['move'] = async (id, parentId, beforeId = '') => {
		const moved = { ...list.find((n) => n.id === id)!, parentId };
		const rest = list.filter((n) => n.id !== id);
		const at = beforeId ? rest.findIndex((n) => n.id === beforeId) : rest.length;
		list = rest.toSpliced(at, 0, moved);
	};
	return {
		api: { move, tree: async () => ({ nodes: list, canEditRoot: true }) as Awaited<ReturnType<Api['tree']>> },
		get nodes() { return list; },
		drop: (...ids: string[]) => void (list = list.filter((n) => !ids.includes(n.id))),
		add: (n: TreeNode) => void (list = [...list, n]),
		ids: (parent: string) => list.filter((n) => n.parentId === parent).map((n) => n.id).join('')
	};
}

test('stellt nach dem Verschieben mehrerer Nachbarn die alte Reihenfolge her', async () => {
	const t = tree(node('z'), node('a'), node('b'), node('c'), node('d'), node('e'));
	const steps = undoMove(t.api, childrenByParent(t.nodes), ['b', 'c', 'e'], 'z');
	for (const id of ['b', 'c', 'e']) await t.api.move(id, 'z');
	assert.equal(t.ids(''), 'zad');
	for (const s of steps) await s.run();
	assert.equal(t.ids(''), 'zabcde');
	assert.equal(t.ids('z'), '');
});

test('hängt hinten an, wenn der frühere Nachbar fehlt, und übergeht fremd Verschobenes', async () => {
	const t = tree(node('y'), node('z'), node('a'), node('b'));
	const steps = undoMove(t.api, childrenByParent(t.nodes), ['a'], 'z');
	await t.api.move('a', 'z');
	await t.api.move('b', 'y');
	await steps[0]!.run();
	assert.equal(t.ids(''), 'yza');
	await t.api.move('a', 'y');
	await assert.rejects(steps[0]!.run(), ChangedMeanwhile);
	assert.equal(t.ids('y'), 'ba');
});

test('stellt Gelöschtes an der alten Stelle wieder her', async () => {
	const t = tree(node('a'), node('b'), node('c'), node('d'));
	const before = childrenByParent(t.nodes);
	const gone = t.nodes.filter((n) => 'acd'.includes(n.id));
	t.drop('a', 'c', 'd');
	const undelete = async (_: string, id: string) => t.add(gone.find((n) => n.id === id)!);
	for (const s of undoRemove({ ...t.api, undelete }, before, ['a', 'c', 'd'])) await s.run();
	assert.equal(t.ids(''), 'abcd');
});

test('lässt einen fremd geänderten Status stehen', async () => {
	let status = 'offline';
	const client = { entry: async () => ({ status }) as Entry, setStatus: async (_: string, s: string) => void (status = s) } as unknown as Api;
	const step = undoStatus(client, { id: 'a', title: 'a' }, 'active', 'offline');
	await step.run();
	assert.equal(status, 'active');
	status = 'maintenance';
	await assert.rejects(step.run(), ChangedMeanwhile);
	assert.equal(status, 'maintenance');
});

test('nimmt nur die eigenen Schlagworte zurück und versucht es bei Gleichzeitigkeit erneut', async () => {
	let entry = { id: 'a', title: 'a', typeId: 'vm', revision: 1, status: '', body: 'x', fields: {}, interfaces: [], ports: [], tags: ['alt', 'beide'] } as unknown as Entry;
	let conflict = true;
	const client = {
		entry: async () => entry,
		updateEntry: async (_: string, revision: number, input: EntryInput) => {
			if (conflict) {
				conflict = false;
				entry = { ...entry, revision: 2, tags: [...entry.tags, 'fremd'] };
			}
			if (revision !== entry.revision) throw new ApiError(409, 'revision_conflict');
			return (entry = { ...entry, revision: revision + 1, tags: input.tags ?? [] });
		}
	} as unknown as Api;
	const change = await changeTags(client, new Map(), 'a', ['neu', 'beide'], []);
	assert.deepEqual(change, { added: ['neu'], removed: [] });
	assert.deepEqual(entry.tags, ['alt', 'beide', 'fremd', 'neu']);
	await undoTags(client, new Map(), entry, change).run();
	assert.deepEqual(entry.tags, ['alt', 'beide', 'fremd']);
});

test('Symbol und Geräteart: zurück geht es nur, wenn niemand anderes geändert hat', async () => {
	let entry = { id: 'a', title: 'a', typeId: 'device', revision: 1, icon: '', status: '', body: '', tags: [], fields: { device_type: 'router' }, interfaces: [], ports: [] } as unknown as Entry;
	const types = new Map([['device', { id: 'device', fields: [{ key: 'device_type', kind: 'select' }] } as unknown as EntryType]]);
	let saved = 0;
	const client = {
		entry: async () => entry,
		updateEntry: async (_: string, revision: number, e: EntryInput) => {
			saved++;
			return (entry = { ...entry, ...e, revision: revision + 1 } as Entry);
		}
	} as unknown as Api;
	assert.equal(await changeLook(client, types, 'a', 'icon', 'cloud'), '');
	assert.equal(await changeLook(client, types, 'a', 'device_type', 'nas'), 'router');
	assert.equal(await changeLook(client, types, 'a', 'icon', 'cloud'), 'cloud');
	assert.equal(saved, 2, 'ohne Änderung wird nicht gespeichert');
	assert.deepEqual([entry.icon, entry.fields.device_type], ['cloud', 'nas']);
	await undoLook(client, types, entry, 'device_type', 'router', 'nas').run();
	assert.equal(entry.fields.device_type, 'router');
	entry = { ...entry, icon: 'mail' };
	await assert.rejects(undoLook(client, types, entry, 'icon', '', 'cloud').run(), ChangedMeanwhile);
	assert.equal(entry.icon, 'mail');
});

test('eine schon wieder angelegte Beziehung ist kein Fehler', async () => {
	const failing = (e: Error) => ({ createRelation: async () => { throw e; } }) as unknown as Api;
	const relation = { sourceId: 'a', targetId: 'b', type: 'runs_on', note: '' } as Parameters<typeof undoRelation>[1];
	await undoRelation(failing(new ApiError(422, 'validation', { targetId: 'duplicate' })), relation, 'b').run();
	await assert.rejects(undoRelation(failing(new ApiError(404, 'not_found')), relation, 'b').run());
});
