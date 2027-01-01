/** Zeigt Bytes in der Einheit, in der sie glatt aufgehen: 128 GB bleibt 128 GB, 64 GiB bleibt 64 GiB. */
export function formatSize(bytes: number, locale: string): string {
	const scale = (base: number, units: string[]) => {
		let value = bytes;
		let i = 0;
		while (value >= base && i < units.length - 1) {
			value /= base;
			i++;
		}
		return { value, unit: units[i] };
	};
	const decimal = scale(1000, ['B', 'kB', 'MB', 'GB', 'TB', 'PB']);
	const binary = scale(1024, ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']);
	const digits = (n: number) => String(Number(n.toFixed(6))).length;
	const best = digits(binary.value) < digits(decimal.value) ? binary : decimal;
	return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(best.value)} ${best.unit}`;
}

/** Für Dateigrößen zählt die Größenordnung, nicht das genaue Byte. */
export function formatFileSize(bytes: number, locale: string): string {
	const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'];
	let i = 0;
	for (; bytes >= 1000 && i < units.length - 1; i++) bytes /= 1000;
	return new Intl.NumberFormat(locale, { style: 'unit', unit: units[i], unitDisplay: 'short', maximumFractionDigits: i ? 1 : 0 }).format(bytes);
}

/** Wert für das Eingabefeld, den der Server verlustfrei wieder einliest. */
export function editableSize(bytes: string): string {
	const n = Number(bytes);
	if (!Number.isSafeInteger(n) || n === 0) return bytes;
	for (const [base, units] of [
		[1000, ['kB', 'MB', 'GB', 'TB', 'PB']],
		[1024, ['KiB', 'MiB', 'GiB', 'TiB', 'PiB']]
	] as const) {
		for (let i = units.length; i > 0; i--) {
			if (n % base ** i === 0) return `${n / base ** i} ${units[i - 1]}`;
		}
	}
	return bytes;
}

export function formatRelative(iso: string, locale: string, now = Date.now()): string {
	const seconds = Math.min(0, (Date.parse(iso) - now) / 1000);
	const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
	if (seconds > -60) return rtf.format(0, 'minute');
	if (seconds > -3600) return rtf.format(Math.trunc(seconds / 60), 'minute');
	if (seconds > -86400) return rtf.format(Math.trunc(seconds / 3600), 'hour');
	if (seconds > -30 * 86400) return rtf.format(Math.trunc(seconds / 86400), 'day');
	return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(iso));
}

export function formatDate(day: string, locale: string): string {
	// Reine Tagesangaben in UTC, sonst verschiebt die Zeitzone das Datum.
	return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(day));
}

export const formatMoment = (iso: string, locale: string) =>
	new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));

/** Ende des Tages in der eigenen Zeitzone, wie man ein Ablaufdatum versteht. */
export const endOfDay = (day: string) => new Date(`${day}T23:59:59`).toISOString();

/** Heutiges Datum plus Tage als Wert für ein Datumsfeld. */
export function dayFromNow(days: number, now = new Date()): string {
	const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() + days);
	return [d.getFullYear(), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0')].join('-');
}

export const splitList = (s: string) => s.split(/[,;\s]+/).filter(Boolean);
