import { defineConfig } from '@playwright/test';

/** Prüft ein laufendes, leeres Racklore. Aufruf siehe README.md. */
export default defineConfig({
	testDir: './e2e',
	outputDir: './test-results',
	globalSetup: './e2e/setup.ts',
	forbidOnly: !!process.env.CI,
	timeout: 20_000,
	expect: { timeout: 5_000 },
	fullyParallel: true,
	workers: 4,
	reporter: 'list',
	use: {
		baseURL: process.env.RACKLORE_URL ?? 'http://localhost:8080',
		storageState: 'test-results/.auth.json',
		locale: 'de-DE',
		colorScheme: 'dark',
		viewport: { width: 1280, height: 800 },
		screenshot: 'only-on-failure'
	}
});
