/** Liefert die gedrückte Taste als Text, etwa "mod+k", "?" oder "N". Leer, wenn sie uns nicht angeht. */
export function combo(e: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey'>, mac: boolean): string {
	const mod = mac ? e.metaKey : e.ctrlKey;
	const foreign = mac ? e.ctrlKey : e.metaKey;
	if (foreign || e.altKey) return '';
	if (mod) return `mod+${e.key.toLowerCase()}`;
	return e.key.length === 1 ? e.key : '';
}

/** Wer gerade schreibt oder einen Dialog offen hat, meint keine Kurzbefehle. */
export function typing(target: EventTarget | null): boolean {
	return (target instanceof HTMLElement && (target.isContentEditable || !!target.closest('input, textarea, select, [role=menu]'))) || !!document.querySelector('dialog[open]');
}
