import { getDocument, GlobalWorkerOptions, type PDFDocumentProxy } from 'pdfjs-dist';
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?url';
import { api, contentUrl, type FileInfo } from './api/client.ts';

GlobalWorkerOptions.workerSrc = worker;

const data = (dir: string) => new URL(`/_app/pdfjs/${dir}/`, location.origin).href;

export const openPDF = (file: string, version: number) =>
	getDocument({
		url: contentUrl(file, version),
		cMapUrl: data('cmaps'),
		standardFontDataUrl: data('standard_fonts'),
		wasmUrl: data('wasm'),
		useWasm: false, // siehe vite.config.ts
		enableXfa: false
	});

const MAX_TEXT = 1_000_000;

async function readText(doc: PDFDocumentProxy): Promise<string> {
	const parts: string[] = [];
	let length = 0;
	for (let n = 1; n <= doc.numPages && length < MAX_TEXT; n++) {
		const page = await doc.getPage(n);
		const { items } = await page.getTextContent();
		const text = items.map((i) => ('str' in i ? i.str + (i.hasEOL ? '\n' : '') : '')).join('');
		parts.push(text);
		length += text.length;
		page.cleanup();
	}
	return parts.join('\n').slice(0, MAX_TEXT);
}

/** Der Server kann PDFs nicht lesen. Deshalb liest der Browser den Text und reicht ihn für die Suche nach. */
export async function indexText(file: FileInfo) {
	const task = openPDF(file.id, file.version);
	try {
		await api.setFileText(file.id, file.version, await readText(await task.promise));
	} finally {
		await task.destroy();
	}
}
