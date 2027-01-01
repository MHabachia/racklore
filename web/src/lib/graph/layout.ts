/** Wunschabstand verbundener Einträge. Eine Einheit entspricht beim Export einem Pixel. */
export const SPACING = 70;

/**
 * Ordnet einen Graphen mit abstoßenden Knoten und ziehenden Kanten an (Fruchterman-Reingold).
 * Nahe Knoten zählen einzeln, entfernte je Rasterzelle zusammengefasst, sonst wüchse der Aufwand quadratisch.
 * Gleiche Eingaben ergeben die gleiche Anordnung.
 *
 * @param edges Knotennummern paarweise
 * @param start vorhandene Positionen (x, y je Knoten); NaN = noch keine
 * @param pinned Knoten mit vorhandener Position bleiben liegen
 */
export function layout(count: number, edges: Int32Array, start?: Float64Array, pinned = false): Float64Array {
	const pos = new Float64Array(count * 2);
	const fixed = new Uint8Array(count);
	seed(count, edges, pos);
	if (start) {
		for (let i = 0; i < count; i++) {
			if (Number.isNaN(start[2 * i]!)) continue;
			pos[2 * i] = start[2 * i]!;
			pos[2 * i + 1] = start[2 * i + 1]!;
			fixed[i] = pinned ? 1 : 0;
		}
		if (pinned) besideNeighbours(edges, pos, fixed);
	}
	if (count < 2 || !fixed.includes(0)) return pos;

	const force = new Float64Array(count * 2);
	const iterations = count > 4000 ? 120 : 260;
	let heat = pinned ? SPACING : SPACING * Math.sqrt(count) * 0.25;
	const cooling = (1 / heat) ** (1 / iterations); // endet bei etwa einer Einheit je Schritt
	for (let step = 0; step < iterations; step++, heat *= cooling) {
		force.fill(0);
		repel(count, pos, force);
		for (let e = 0; e < edges.length; e += 2) {
			const a = 2 * edges[e]!;
			const b = 2 * edges[e + 1]!;
			const dx = pos[b]! - pos[a]!;
			const dy = pos[b + 1]! - pos[a + 1]!;
			const pull = Math.hypot(dx, dy) / SPACING;
			force[a]! += dx * pull;
			force[a + 1]! += dy * pull;
			force[b]! -= dx * pull;
			force[b + 1]! -= dy * pull;
		}
		for (let i = 0; i < count; i++) {
			if (fixed[i]!) continue;
			// Der Zug zur Mitte hält getrennte Gruppen beisammen.
			const fx = force[2 * i]! - (pinned ? 0 : pos[2 * i]! * 0.5);
			const fy = force[2 * i + 1]! - (pinned ? 0 : pos[2 * i + 1]! * 0.5);
			const length = Math.hypot(fx, fy);
			if (length === 0) continue;
			const move = Math.min(length, heat) / length;
			pos[2 * i]! += fx * move;
			pos[2 * i + 1]! += fy * move;
		}
	}
	return pos;
}

/** Startet auf einer Spirale in Reihenfolge der Verbindungen, damit Zusammengehöriges nah beginnt. */
function seed(count: number, edges: Int32Array, pos: Float64Array) {
	const neighbours: number[][] = Array.from({ length: count }, () => []);
	for (let e = 0; e < edges.length; e += 2) {
		neighbours[edges[e]!]!.push(edges[e + 1]!);
		neighbours[edges[e + 1]!]!.push(edges[e]!);
	}
	const seen = new Uint8Array(count);
	let rank = 0;
	for (let i = 0; i < count; i++) {
		if (seen[i]!) continue;
		const queue = [i];
		seen[i] = 1;
		for (let q = 0; q < queue.length; q++) {
			const angle = rank * 2.399963; // goldener Winkel
			const radius = SPACING * 0.6 * Math.sqrt(rank++);
			pos[2 * queue[q]!] = Math.cos(angle) * radius;
			pos[2 * queue[q]! + 1] = Math.sin(angle) * radius;
			for (const n of neighbours[queue[q]!]!) {
				if (!seen[n]!) {
					seen[n] = 1;
					queue.push(n);
				}
			}
		}
	}
}

/** Neue Knoten beginnen neben einem schon platzierten Nachbarn. */
function besideNeighbours(edges: Int32Array, pos: Float64Array, fixed: Uint8Array) {
	for (let e = 0; e < edges.length; e += 2) {
		for (const [a, b] of [[edges[e]!, edges[e + 1]!], [edges[e + 1]!, edges[e]!]] as const) {
			if (fixed[a]! || !fixed[b]!) continue;
			pos[2 * a] = pos[2 * b]! + Math.cos(a * 2.399963) * SPACING;
			pos[2 * a + 1] = pos[2 * b + 1]! + Math.sin(a * 2.399963) * SPACING;
		}
	}
}

function repel(count: number, pos: Float64Array, force: Float64Array) {
	let minX = Infinity;
	let minY = Infinity;
	let maxX = -Infinity;
	let maxY = -Infinity;
	for (let i = 0; i < count; i++) {
		minX = Math.min(minX, pos[2 * i]!);
		maxX = Math.max(maxX, pos[2 * i]!);
		minY = Math.min(minY, pos[2 * i + 1]!);
		maxY = Math.max(maxY, pos[2 * i + 1]!);
	}
	const side = Math.max(1, Math.min(24, Math.floor(Math.sqrt(count / 3))));
	const size = Math.max(maxX - minX, maxY - minY, 1) / side + 1e-6;
	const cells: number[][] = Array.from({ length: side * side }, () => []);
	const sumX = new Float64Array(side * side);
	const sumY = new Float64Array(side * side);
	const column = (i: number) => Math.min(side - 1, Math.floor((pos[2 * i]! - minX) / size));
	const row = (i: number) => Math.min(side - 1, Math.floor((pos[2 * i + 1]! - minY) / size));
	for (let i = 0; i < count; i++) {
		const c = row(i) * side + column(i);
		cells[c]!.push(i);
		sumX[c]! += pos[2 * i]!;
		sumY[c]! += pos[2 * i + 1]!;
	}
	const push = (i: number, x: number, y: number, weight: number, tie: number) => {
		let dx = pos[2 * i]! - x;
		let dy = pos[2 * i + 1]! - y;
		let d2 = dx * dx + dy * dy;
		if (d2 < 0.01) {
			// Aufeinanderliegende Knoten brauchen eine Richtung.
			dx = Math.cos(tie);
			dy = Math.sin(tie);
			d2 = 1;
		}
		const strength = (SPACING * SPACING * weight) / d2;
		force[2 * i]! += dx * strength;
		force[2 * i + 1]! += dy * strength;
	};
	for (let i = 0; i < count; i++) {
		const cx = column(i);
		const cy = row(i);
		for (let c = 0; c < cells.length; c++) {
			const members = cells[c]!;
			if (!members.length) continue;
			if (Math.abs((c % side) - cx) > 1 || Math.abs(Math.floor(c / side) - cy) > 1) {
				push(i, sumX[c]! / members.length, sumY[c]! / members.length, members.length, i);
			} else {
				for (const j of members) if (j !== i) push(i, pos[2 * j]!, pos[2 * j + 1]!, 1, i + 1);
			}
		}
	}
}
