/** Bewertet einen Titel für die Suche in der Befehlspalette. Kleiner ist besser, null heißt kein Treffer. */
export function score(title: string, words: string[]): number | null {
	const text = fold(title);
	let sum = 0;
	for (const w of words) {
		const at = text.indexOf(w);
		if (at < 0) return null;
		sum += at === 0 ? 0 : /[\s\-_./:]/.test(text[at - 1]!) ? 1 : 3;
	}
	return sum + text.length / 1000;
}

export const fold = (s: string) => s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '');
export const wordsOf = (query: string) => fold(query).split(/\s+/).filter(Boolean);

/** Die besten Treffer. Bei gleicher Güte bleibt die Reihenfolge der Liste. */
export function best<T>(list: Iterable<T>, title: (item: T) => string, words: string[], limit: number): T[] {
	const found: { item: T; score: number }[] = [];
	for (const item of list) {
		const s = score(title(item), words);
		if (s !== null) found.push({ item, score: s });
	}
	return found.sort((a, b) => a.score - b.score).slice(0, limit).map((f) => f.item);
}
