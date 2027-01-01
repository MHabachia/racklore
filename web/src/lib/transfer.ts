import { m } from '#lib/paraglide/messages.js';
import { workspace } from '#lib/workspace.svelte.ts';

export const hasFiles = (data: DataTransfer | null) => data?.types.includes('Files') ?? false;

/** Office legt neben Text auch ein Bild davon in die Zwischenablage; dann ist der Text gemeint. */
export const pastedFiles = (data: DataTransfer | null): File[] => (data && !data.types.includes('text/plain') ? [...data.files] : []);

/** Ordner kommen als leere Datei an, die sich nicht lesen lässt. */
export function droppedFiles(data: DataTransfer | null): File[] {
	const items = [...(data?.items ?? [])].filter((i) => i.kind === 'file');
	const files = items.filter((i) => !i.webkitGetAsEntry()?.isDirectory).map((i) => i.getAsFile()).filter((f) => f !== null);
	if (files.length < items.length) workspace.notice = m.upload_folder();
	return files;
}
