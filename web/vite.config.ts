import { paraglideVitePlugin } from '@inlang/paraglide-js';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { readdirSync, readFileSync } from 'node:fs';
import { defineConfig, type Plugin } from 'vite';

/**
 * Zeichentabellen, Ersatzschriften und Bilddekoder, die pdf.js erst bei Bedarf nachlädt.
 * Statt WebAssembly die JavaScript-Fassungen, damit die CSP keine Ausnahme braucht.
 */
const pdfData = (): Plugin => ({
	name: 'pdf-data',
	generateBundle() {
		if (this.environment.name !== 'client') return;
		const wanted: Record<string, RegExp> = { cmaps: /\.bcmap$/, standard_fonts: /^(Foxit|Liberation).*\.(pfb|ttf)$/, wasm: /_nowasm_fallback\.js$/ };
		for (const [dir, pattern] of Object.entries(wanted)) {
			for (const name of readdirSync(`node_modules/pdfjs-dist/${dir}`).filter((n) => pattern.test(n)))
				this.emitFile({ type: 'asset', fileName: `_app/pdfjs/${dir}/${name}`, source: readFileSync(`node_modules/pdfjs-dist/${dir}/${name}`) });
		}
	}
});

export default defineConfig({
	plugins: [
		paraglideVitePlugin({
			project: './project.inlang',
			outdir: './src/lib/paraglide',
			strategy: ['localStorage', 'preferredLanguage', 'baseLocale']
		}),
		pdfData(),
		sveltekit({ adapter: adapter({ fallback: 'index.html' }) })
	],
	// Für die Entwicklung: "npm run dev" neben einem laufenden Racklore-Server.
	server: { proxy: { '/api': 'http://localhost:8080' } }
});
