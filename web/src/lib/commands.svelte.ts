export interface Command {
	id: string;
	label: string;
	icon: string;
	/** Taste oder Folge wie "g m". */
	keys?: string;
	run: () => void;
}

const KEY = 'racklore-single-keys';

function enabled(): boolean {
	try {
		return localStorage.getItem(KEY) !== 'off';
	} catch {
		return true;
	}
}

/** Was die offene Seite zur Befehlspalette und zu den Kurzbefehlen beiträgt. */
class Commands {
	page = $state.raw<Command[]>([]);
	/** Einzelne Buchstaben stören bei Spracheingabe und müssen sich abschalten lassen (WCAG 2.1.4). */
	single = $state(enabled());

	offer(list: Command[]): () => void {
		this.page = list;
		return () => {
			if (this.page === list) this.page = [];
		};
	}

	setSingle(on: boolean) {
		this.single = on;
		try {
			localStorage.setItem(KEY, on ? 'on' : 'off');
		} catch {
			// Ohne Speicher gilt die Wahl bis zum Neuladen.
		}
	}
}
export const commands = new Commands();
export const isMac = /Mac|iP(hone|ad)/.test(navigator.platform);
export const showKeys = (keys: string) => keys.replace('mod+', isMac ? '⌘' : `${ctrl()}+`).replace(/([+⌘])([a-z])$/, (_, mod: string, k: string) => mod + k.toUpperCase());
const ctrl = () => (document.documentElement.lang === 'de' ? 'Strg' : 'Ctrl');
