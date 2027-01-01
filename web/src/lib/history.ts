import type { CheckHistory } from './api/client.ts';

type Hour = CheckHistory['hours'][number];

export interface Day {
	start: Date;
	/** Anteil von 0 bis 1 oder null, wenn an diesem Tag nichts gemessen wurde. */
	uptime: number | null;
	/** Mittlere Antwortzeit gelungener Prüfungen oder null. */
	latency: number | null;
}

/** Fasst Stunden zu Tagen der eigenen Zeitzone zusammen, der heutige steht zuletzt. */
export function days(hours: readonly Hour[], count: number, now = new Date()): Day[] {
	const start = (back: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - back);
	const sums = new Map<number, { up: number; down: number; latency: number; good: number }>();
	for (const h of hours) {
		const at = new Date(h.at);
		const key = new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime();
		const s = sums.get(key) ?? { up: 0, down: 0, latency: 0, good: 0 };
		const good = h.checks - h.failed;
		sums.set(key, { up: s.up + h.upS, down: s.down + h.downS, latency: s.latency + h.latencyMs * good, good: s.good + good });
	}
	return Array.from({ length: count }, (_, i) => {
		const day = start(count - 1 - i);
		const s = sums.get(day.getTime());
		return { start: day, uptime: s && s.up + s.down > 0 ? s.up / (s.up + s.down) : null, latency: s?.good ? s.latency / s.good : null };
	});
}

/** Rundet ab, damit ein Ausfall nie als 100 % erscheint. */
export function formatShare(share: number, locale: string): string {
	const digits = share >= 0.99 ? 2 : 1;
	const scale = 100 * 10 ** digits;
	// Der kleine Zuschlag gleicht nur Rechenfehler aus: 0,57 * 1000 ergibt 569,99…
	const floored = share >= 1 ? 1 : Math.floor(share * scale + 1e-6) / scale;
	return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: digits }).format(floored);
}

export function formatDuration(ms: number, locale: string): string {
	const minutes = Math.max(1, Math.round(ms / 60_000));
	const unit = (value: number, name: 'minute' | 'hour' | 'day') => new Intl.NumberFormat(locale, { style: 'unit', unit: name, unitDisplay: 'short' }).format(value);
	const parts = minutes < 60 ? [unit(minutes, 'minute')]
		: minutes < 1440 ? [unit(Math.floor(minutes / 60), 'hour'), minutes % 60 && unit(minutes % 60, 'minute')]
		: [unit(Math.floor(minutes / 1440), 'day'), Math.floor((minutes % 1440) / 60) && unit(Math.floor((minutes % 1440) / 60), 'hour')];
	return parts.filter(Boolean).join(' ');
}

/** Linienzüge der Antwortzeit. Stunden ohne gelungene Prüfung unterbrechen die Linie. */
export function latencyPaths(hours: readonly Hour[], from: number, to: number, width: number, height: number): { paths: string[]; max: number } {
	const good = hours.filter((h) => h.checks > h.failed && Date.parse(h.at) >= from);
	const max = Math.max(1, ...good.map((h) => h.latencyMs));
	const paths: string[] = [];
	let last = -Infinity;
	for (const h of good) {
		const at = Date.parse(h.at);
		const point = `${((at - from) / (to - from) * width).toFixed(1)} ${(height - (h.latencyMs / max) * height).toFixed(1)}`;
		if (at - last > 3_600_000) paths.push(`M${point}h0.1`); // auch eine einzelne Stunde bleibt sichtbar
		else paths[paths.length - 1] += `L${point}`;
		last = at;
	}
	return { paths, max };
}
