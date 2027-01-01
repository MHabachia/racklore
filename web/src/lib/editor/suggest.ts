export type Trigger = { kind: 'slash' | 'link'; query: string; length: number };

/** Erkennt "/befehl" am Wortanfang und "[[titel" direkt vor dem Cursor. */
export function findTrigger(before: string): Trigger | null {
	const link = /\[\[([^[\]\n]{0,80})$/.exec(before);
	if (link) return { kind: 'link', query: link[1]!, length: link[0].length };
	const slash = /(?:^|\s)\/([\p{L}\p{N}-]{0,30})$/u.exec(before);
	return slash ? { kind: 'slash', query: slash[1]!, length: slash[1]!.length + 1 } : null;
}

const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/** Treffer am Wortanfang stehen vor Treffern mitten im Wort. */
export function rank<T>(items: T[], query: string, text: (item: T) => string, limit = 12): T[] {
	const q = fold(query.trim());
	if (!q) return items.slice(0, limit);
	const scored: { item: T; score: number }[] = [];
	for (const item of items) {
		const t = fold(text(item));
		const at = t.indexOf(q);
		if (at < 0) continue;
		scored.push({ item, score: at === 0 ? 0 : /[\s\p{P}]/u.test(t[at - 1]!) ? 1 : 2 });
	}
	return scored.sort((a, b) => a.score - b.score).slice(0, limit).map((s) => s.item);
}
