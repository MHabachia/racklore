export interface Diagram { src: string; width: number; height: number }

/**
 * Zeichnet Mermaid als Bildadresse. Als <img> kann das SVG weder Skripte ausführen noch etwas
 * nachladen, und seine Inline-Stile berühren die CSP der Anwendung nicht.
 */
export async function renderDiagram(source: string, dark: boolean): Promise<Diagram> {
	const { default: mermaid } = await import('mermaid');
	const { svg, width, height } = await mermaid.render('diagram', source, {
		// Die Schrift der Anwendung steht innerhalb eines Bildes nicht zur Verfügung.
		config: { startOnLoad: false, securityLevel: 'strict', theme: dark ? 'dark' : 'neutral', fontFamily: 'Arial, Helvetica, sans-serif' }
	});
	return { src: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`, width, height };
}
