import { api, type EntryInput, type Finding } from './api/client.ts';

/** Sichert den Bearbeitungsstand eines Eintrags und meldet, wer ihn gerade ebenfalls bearbeitet. */
export class DraftSaver {
	editors = $state.raw<string[]>([]);
	/** Vermutete Zugangsdaten im zuletzt gesicherten Text. */
	secrets = $state.raw<Finding[]>([]);
	state = $state<'idle' | 'saved' | 'failed'>('idle');
	#last = '';
	#timer: ReturnType<typeof setTimeout> | undefined;
	#poll: ReturnType<typeof setInterval> | undefined;
	#running: Promise<void> = Promise.resolve();

	constructor(readonly id: string) {}

	begin(content: string, editors: string[] = []) {
		this.#last = content;
		this.editors = editors;
		this.state = 'idle';
		this.#poll ??= setInterval(async () => {
			try {
				this.editors = (await api.draft(this.id)).editors;
			} catch {
				// Nur ein Hinweis. Beim Sichern des Entwurfs fällt ein Ausfall ohnehin auf.
			}
		}, 30_000);
	}

	changed(revision: number, content: EntryInput) {
		clearTimeout(this.#timer);
		const text = JSON.stringify(content);
		if (text === this.#last) return;
		this.#timer = setTimeout(() => {
			this.#timer = undefined;
			this.#running = this.#running.then(async () => {
				try {
					({ editors: this.editors, secrets: this.secrets } = await api.saveDraft(this.id, revision, content));
					this.#last = text;
					this.state = 'saved';
				} catch {
					this.state = 'failed';
				}
			});
		}, 1500);
	}

	isSaved = (content: string) => content === this.#last;

	/** Wartet laufende Sicherungen ab, damit nach dem Speichern kein alter Entwurf zurückbleibt. */
	async end() {
		clearTimeout(this.#timer);
		clearInterval(this.#poll);
		this.#poll = undefined;
		await this.#running;
	}
}
