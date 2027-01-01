import type { Finding } from './api/client.ts';

/** Ein Schlüsselblock geht über mehrere Zeilen, ihn muss jemand selbst entfernen. */
export const replaceable = (f: Finding) => f.rule !== 'private_key';

/** Setzt anstelle des Werts einen Verweis auf den Passwortmanager. */
export function replaceSecret(body: string, f: Finding, label: string, url: string): string {
	const lines = body.split('\n');
	const line = lines[f.line - 1];
	if (line === undefined || !replaceable(f)) return body;
	let { start, end } = f;
	let text = `<${label}>`;
	const fenced = lines.slice(0, f.line - 1).filter((l) => /^\s{0,3}(```|~~~)/.test(l)).length % 2 === 1;
	if (f.rule === 'url_password') text = '***';
	else if (!fenced) {
		// In Anführungszeichen oder Code gesetzt wäre der Verweis kein Verweis mehr.
		const before = line[start - 1];
		if (before && '"\'`'.includes(before) && line[end] === before) {
			start--;
			end++;
		}
		text = url ? `[${label}](${url})` : `(${label})`;
	}
	lines[f.line - 1] = line.slice(0, start) + text + line.slice(end);
	return lines.join('\n');
}
