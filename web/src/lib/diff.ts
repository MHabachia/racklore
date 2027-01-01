export type DiffLine = { op: ' ' | '+' | '-'; text: string };

/** Zeilenweiser Vergleich nach Myers. Bei sehr verschiedenen Texten gilt der Rest als vollständig ersetzt. */
export function diffLines(before: string, after: string, maxEdits = 2000): DiffLine[] {
	const a = before === '' ? [] : before.split('\n');
	const b = after === '' ? [] : after.split('\n');
	let start = 0;
	while (start < a.length && start < b.length && a[start] === b[start]) start++;
	let end = 0;
	while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
	const line = (op: DiffLine['op']) => (text: string): DiffLine => ({ op, text });
	return [
		...a.slice(0, start).map(line(' ')),
		...middle(a.slice(start, a.length - end), b.slice(start, b.length - end), maxEdits),
		...a.slice(a.length - end).map(line(' '))
	];
}

function middle(a: string[], b: string[], maxEdits: number): DiffLine[] {
	const replaced = (): DiffLine[] => [...a.map((text) => ({ op: '-' as const, text })), ...b.map((text) => ({ op: '+' as const, text }))];
	if (!a.length || !b.length) return replaced();
	const trace: Map<number, number>[] = [];
	let v = new Map([[1, 0]]);
	const at = (m: Map<number, number>, k: number) => m.get(k) ?? -1;
	for (let d = 0; d <= Math.min(a.length + b.length, maxEdits); d++) {
		trace.push(v);
		v = new Map(v);
		for (let k = -d; k <= d; k += 2) {
			let x = k === -d || (k !== d && at(v, k - 1) < at(v, k + 1)) ? at(v, k + 1) : at(v, k - 1) + 1;
			while (x < a.length && x - k < b.length && a[x] === b[x - k]) x++;
			v.set(k, x);
			if (x >= a.length && x - k >= b.length) return backtrack(a, b, trace);
		}
	}
	return replaced();
}

function backtrack(a: string[], b: string[], trace: Map<number, number>[]): DiffLine[] {
	const out: DiffLine[] = [];
	let x = a.length;
	let y = b.length;
	for (let d = trace.length - 1; d >= 0; d--) {
		const v = trace[d]!;
		const k = x - y;
		const down = k === -d || (k !== d && (v.get(k - 1) ?? -1) < (v.get(k + 1) ?? -1));
		const px = d === 0 ? 0 : v.get(down ? k + 1 : k - 1)!;
		const py = d === 0 ? 0 : px - (down ? k + 1 : k - 1);
		while (x > px && y > py) {
			out.push({ op: ' ', text: a[--x]! });
			y--;
		}
		if (d === 0) break;
		if (down) out.push({ op: '+', text: b[--y]! });
		else out.push({ op: '-', text: a[--x]! });
	}
	return out.reverse();
}

export type Hunk = { skipped: number; lines: DiffLine[] };

/** Fasst lange unveränderte Strecken zusammen. */
export function hunks(lines: DiffLine[], context = 3): Hunk[] {
	const keep = lines.map(() => false);
	lines.forEach((l, i) => {
		if (l.op !== ' ') for (let j = Math.max(0, i - context); j <= Math.min(lines.length - 1, i + context); j++) keep[j] = true;
	});
	const out: Hunk[] = [];
	let skipped = 0;
	lines.forEach((l, i) => {
		if (!keep[i]) return void skipped++;
		if (skipped || !out.length) out.push({ skipped, lines: [] });
		skipped = 0;
		out.at(-1)!.lines.push(l);
	});
	if (skipped && out.length) out.push({ skipped, lines: [] });
	return out;
}
