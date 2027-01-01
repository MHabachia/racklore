import { api, type Check, type EntryType, type FindSummary, type FirstSteps, type LibraryItem, type TreeNode, type User } from './api/client.ts';
import { runEach } from './bulk.ts';
import { pickIcon } from './icons.ts';
import { m } from './paraglide/messages.js';
import { ancestors, childrenByParent } from './tree.ts';
import type { Step } from './undo.ts';

const EXPANDED_KEY = 'racklore-expanded';

function loadExpanded(): string[] {
	try {
		const value: unknown = JSON.parse(localStorage.getItem(EXPANDED_KEY) ?? '[]');
		return Array.isArray(value) ? value.filter((v) => typeof v === 'string') : [];
	} catch {
		return []; // gesperrter oder beschädigter Speicher: Baum startet zugeklappt
	}
}

const NAMED = 5;
const titles = (all: string[]) => all.slice(0, NAMED).join(', ') + (all.length > NAMED ? ` … (+${all.length - NAMED})` : '');

/** Gemeinsamer Zustand der angemeldeten Oberfläche. */
class Workspace {
	user = $state.raw<User | null>(null);
	nodes = $state.raw<TreeNode[]>([]);
	types = $state.raw<EntryType[]>([]);
	library = $state.raw<LibraryItem[]>([]);
	canEditLibrary = $state(false);
	canEditRoot = $state(false);
	expanded = $state.raw<ReadonlySet<string>>(new Set(loadExpanded()));
	/** Letzte Änderung, die sich zurücknehmen lässt. Gilt bis zur nächsten und nur in diesem Tab. */
	undoable = $state.raw<readonly Step[]>([]);
	/** Zählt mit, damit offene Seiten nach dem Zurücknehmen neu laden. */
	restored = $state(0);
	/** Ob zur sichtbaren Meldung der Knopf „Rückgängig“ gehört. */
	offered = $state(false);
	#notice = $state('');
	/** Gemessene Erreichbarkeit je Eintrag. */
	checks = $state.raw<ReadonlyMap<string, Check>>(new Map());
	/** Stand der automatischen Erkennung, nur für die Verwaltung. */
	finds = $state.raw<FindSummary>({ sources: 0, failing: 0, open: 0, issues: 0 });
	/** Stand der ersten Schritte samt freigegebener Netze, nur für die Verwaltung. */
	steps = $state.raw<FirstSteps | null>(null);
	/** Ungelesene Hinweise. */
	unread = $state(0);

	byId = $derived(new Map(this.nodes.map((n) => [n.id, n])));
	children = $derived(childrenByParent(this.nodes));
	typeById = $derived(new Map(this.types.map((t) => [t.id, t])));

	/** Symbol eines Eintrags. Angaben ohne eigenes Symbol, etwa aus Listen und Suche, schlägt der Baum nach. */
	icon(n: { id: string; typeId: string; icon?: string; deviceType?: string }): string {
		const known = n.icon === undefined ? this.byId.get(n.id) : n;
		return pickIcon(known?.icon, known?.deviceType, this.typeById.get(n.typeId)?.icon);
	}

	get notice() {
		return this.#notice;
	}
	set notice(text: string) {
		this.#notice = text;
		this.offered = false;
	}

	/** Meldet eine Änderung und bietet an, sie zurückzunehmen. */
	offerUndo(text: string, steps: readonly Step[]) {
		this.notice = text;
		this.undoable = steps;
		this.offered = steps.length > 0;
	}

	async undo() {
		const steps = this.undoable;
		if (!steps.length) return;
		this.undoable = [];
		this.notice = '';
		const failed = await runEach(steps, (s) => s.run(), undefined, 1); // die Reihenfolge zählt beim Verschieben
		this.notice = failed.length ? m.undo_partly({ titles: titles(failed.map((f) => f.item.title)) }) : m.undone();
		this.restored++;
		await this.refreshTree();
	}

	async load() {
		await Promise.all([this.refreshTree(), this.refreshTypes(), this.refreshLibrary()]);
	}

	async refreshTree() {
		const tree = await api.tree();
		this.nodes = tree.nodes;
		this.canEditRoot = tree.canEditRoot;
	}

	async refreshTypes() {
		this.types = await api.types();
	}

	async refreshLibrary() {
		const { items, canEdit } = await api.library();
		this.library = items;
		this.canEditLibrary = canEdit;
	}

	async refreshChecks() {
		this.checks = new Map((await api.checks()).map((c) => [c.entryId, c]));
	}

	async refreshFinds() {
		if (this.user?.admin) this.finds = await api.findSummary();
	}

	async refreshSteps() {
		if (this.user?.admin) this.steps = await api.firstSteps();
	}

	async showSteps(shown: boolean) {
		await api.showFirstSteps(shown);
		await this.refreshSteps();
	}

	setExpanded(id: string, open: boolean) {
		const next = new Set(this.expanded);
		if (open) next.add(id);
		else next.delete(id);
		this.#store(next);
	}

	reveal(id: string) {
		const missing = ancestors(this.byId, id).filter((n) => !this.expanded.has(n.id));
		if (missing.length) this.#store(new Set([...this.expanded, ...missing.map((n) => n.id)]));
	}

	#store(next: Set<string>) {
		this.expanded = next;
		try {
			localStorage.setItem(EXPANDED_KEY, JSON.stringify([...next]));
		} catch {
			// Ohne Speicher gilt der Zustand nur bis zum Neuladen.
		}
	}

	reset() {
		this.user = null;
		this.nodes = [];
		this.types = [];
		this.library = [];
		this.canEditRoot = false;
		this.unread = 0;
		this.checks = new Map();
		this.steps = null;
		this.finds = { sources: 0, failing: 0, open: 0, issues: 0 };
		this.undoable = [];
		this.notice = '';
	}
}

export const workspace = new Workspace();

export const nodeHref = (n: Pick<TreeNode, 'id' | 'slug'> & { kind?: string }) =>
	n.kind === 'folder' ? `/f/${n.id}` : `/e/${n.id}/${encodeURIComponent(n.slug)}`;
