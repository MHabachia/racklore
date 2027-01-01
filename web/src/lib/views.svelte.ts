import { api, type Display, type SavedView, type ViewConfig, type ViewFilter, type ViewInput } from './api/client.ts';

export const displays: readonly Display[] = ['tree', 'list', 'table', 'cards', 'board', 'timeline', 'rack', 'network'];
export const filterKeys = ['text', 'type', 'status', 'tag', 'folder', 'field', 'value'] as const;

export const emptyFilter = (): ViewFilter => ({ text: '', type: '', status: '', tag: '', folder: '', field: '', value: '' });

/** Eine Ansicht steht vollständig in der Adresse, damit sie sich teilen und zurückblättern lässt. */
export function configFrom(p: Pick<URLSearchParams, 'get'>): ViewConfig {
	const filter = emptyFilter();
	for (const key of filterKeys) filter[key] = p.get(key) ?? '';
	const as = p.get('as') as Display;
	return { display: displays.includes(as) ? as : 'table', filter, sort: p.get('sort') || 'title', desc: p.get('desc') === 'true', columns: p.get('columns')?.split(',').filter(Boolean) ?? [] };
}

export function viewHref(c: ViewConfig, id = ''): string {
	const p = new URLSearchParams();
	const isMap = c.display === 'map';
	if (!isMap) p.set('as', c.display);
	for (const key of filterKeys) if (c.filter[key]) p.set(key, c.filter[key]);
	if (!isMap && c.sort && c.sort !== 'title') p.set('sort', c.sort);
	if (!isMap && c.desc) p.set('desc', 'true');
	if (!isMap && c.columns?.length) p.set('columns', c.columns.join(','));
	if (id) p.set('view', id);
	return `${isMap ? '/map' : '/views'}${p.size ? `?${p}` : ''}`;
}

/** Gespeicherte Ansichten und was davon an der Übersicht hängt. */
class SavedViews {
	list = $state.raw<SavedView[]>([]);
	pinned = $state.raw<string[]>([]);
	canShare = $state(false);
	byId = $derived(new Map(this.list.map((v) => [v.id, v])));

	async load() {
		const { views, pinned, canShare } = await api.views();
		this.list = views;
		this.pinned = pinned;
		this.canShare = canShare;
	}

	async save(id: string, input: ViewInput): Promise<SavedView> {
		const saved = await api.saveView(id, input);
		await this.load();
		return saved;
	}

	async remove(id: string) {
		await api.removeView(id);
		await this.load();
	}

	async pin(ids: string[]) {
		await api.saveDashboard(ids);
		this.pinned = ids;
	}

	togglePin(id: string) {
		return this.pin(this.pinned.includes(id) ? this.pinned.filter((p) => p !== id) : [...this.pinned, id]);
	}

	/** Verschiebt eine angeheftete Ansicht um eine Stelle. */
	shift(id: string, by: 1 | -1) {
		const next = [...this.pinned];
		const from = next.indexOf(id);
		next.splice(from, 1);
		next.splice(Math.max(0, from + by), 0, id);
		return this.pin(next);
	}
}
export const savedViews = new SavedViews();
