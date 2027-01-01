/** Die Clipboard-API gibt es nur über HTTPS; im Heimnetz läuft vieles über HTTP, daher der alte Weg als Ersatz. */
export async function copyText(text: string): Promise<boolean> {
	if (navigator.clipboard) {
		try {
			await navigator.clipboard.writeText(text);
			return true;
		} catch {
			// Zugriff verweigert: unten weiter mit dem alten Weg.
		}
	}
	const previous = document.activeElement;
	const area = document.createElement('textarea');
	area.value = text;
	area.className = 'visually-hidden';
	document.body.append(area);
	area.select();
	const ok = document.execCommand('copy');
	area.remove();
	if (previous instanceof HTMLElement) previous.focus();
	return ok;
}
