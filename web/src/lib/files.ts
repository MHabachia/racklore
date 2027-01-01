import type { FileFolder } from './api/client.ts';

/** Ordner in Baumreihenfolge; exclude lässt einen Ordner samt Unterordnern aus, damit er nicht in sich selbst wandert. */
export function flattenFolders(folders: FileFolder[], exclude = ''): (FileFolder & { level: number })[] {
	const out: (FileFolder & { level: number })[] = [];
	const visit = (parentId: string, level: number) => {
		for (const f of folders) {
			if (f.parentId !== parentId || f.id === exclude) continue;
			out.push({ ...f, level });
			visit(f.id, level + 1);
		}
	};
	visit('', 0);
	return out;
}

/** Weg von außen bis zum Ordner selbst. */
export function folderPath(folders: FileFolder[], id: string): FileFolder[] {
	const out: FileFolder[] = [];
	for (let f = folders.find((x) => x.id === id); f && !out.includes(f); f = folders.find((x) => x.id === f!.parentId)) out.unshift(f);
	return out;
}
