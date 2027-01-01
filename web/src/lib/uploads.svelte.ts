import { api, ApiError, type FileInfo, type Uploaded } from './api/client.ts';
import { errorText, fieldErrors } from './messages.ts';

export interface Upload {
	id: number;
	name: string;
	share: number;
	state: 'waiting' | 'running' | 'done' | 'failed';
	error: string;
	result?: Uploaded;
}

const PARALLEL = 3;

/** Uploads laufen weiter, wenn man die Seite innerhalb der Anwendung wechselt. */
class Uploads {
	list = $state<Upload[]>([]);
	/** Zählt fertige Uploads, damit offene Listen neu laden. */
	finished = $state(0);
	#next = 1;
	#running = 0;
	#queue: (() => void)[] = [];
	#limit: Promise<number> | undefined;

	/** Liefert die erfolgreich hochgeladenen Dateien in der Reihenfolge der Auswahl. */
	async add(files: File[], to: { folder?: string; entry?: string } | { version: string }): Promise<FileInfo[]> {
		const done = await Promise.all(
			files.map((file) =>
				this.#run(file, (progress) => ('version' in to ? api.uploadVersion(to.version, file, progress) : api.upload(file, to, progress)))
			)
		);
		return done.filter((f) => f !== null);
	}

	dismiss(id: number) {
		this.list = this.list.filter((u) => u.id !== id);
	}

	async #run(file: File, send: (progress: (share: number) => void) => Promise<Uploaded>): Promise<FileInfo | null> {
		const id = this.#next++;
		this.list.push({ id, name: file.name, share: 0, state: 'waiting', error: '' });
		const item = this.list.at(-1)!; // der beobachtete Stand, nicht das übergebene Objekt
		if (this.#running >= PARALLEL) await new Promise<void>((resolve) => this.#queue.push(resolve));
		else this.#running++;
		try {
			// Vorab prüfen: Bricht der Server mitten im Senden ab, sieht der Browser nur einen Verbindungsfehler.
			this.#limit ??= api.files({ limit: 1 }).then((r) => r.maxUpload);
			if (file.size > (await this.#limit)) throw new ApiError(413, 'too_large');
			item.state = 'running';
			const result = await send((share) => (item.share = share));
			item.state = 'done';
			item.result = result;
			this.finished++;
			if (result.file.needsText) void this.#readPDF(result.file);
			if (!result.duplicates.length && !result.unchanged) setTimeout(() => this.dismiss(id), 4000);
			return result.file;
		} catch (e) {
			this.#limit = e instanceof ApiError && e.code === 'too_large' ? this.#limit : undefined;
			item.state = 'failed';
			item.error = [errorText(e), ...Object.values(fieldErrors(e))].join(' ');
			return null;
		} finally {
			const next = this.#queue.shift();
			if (next) next();
			else this.#running--;
		}
	}

	async #readPDF(file: FileInfo) {
		try {
			await (await import('./pdf.ts')).indexText(file);
		} catch (e) {
			console.error(e); // die Datei ist gespeichert, nur ihr Text bleibt vorerst unauffindbar
		}
	}
}

export const uploads = new Uploads();
