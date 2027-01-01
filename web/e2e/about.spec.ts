import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const accessible = async (page: Page) => expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);
const newer = { version: 'v0.1.0-beta.12', publishedAt: '2027-01-02T10:00:00Z' };

/** Die Antworten kommen von hier, damit kein Test GitHub fragt. Suche und Rechte prüfen die Servertests. */
async function fakeAbout(page: Page, start: object | null, found: object = {}) {
	let updates: object | null = start && { auto: false, error: '', ...start };
	await page.route('**/api/v1/about', (r) => r.fulfill({ json: { version: 'v0.1.0-beta.11', ...(updates ? { updates } : {}) } }));
	await page.route('**/api/v1/updates/check', (r) => r.fulfill({ json: (updates = { ...updates, checkedAt: '2027-01-02T12:00:00Z', ...found }) }));
	await page.route('**/api/v1/updates', (r) => r.fulfill({ json: (updates = { ...updates, ...(r.request().postDataJSON() as { auto: boolean }) }) }));
}
const search = (page: Page) => page.getByRole('button', { name: 'Nach Updates suchen' }).click();

test('Vom Benutzermenü zur Info-Seite, der Server nennt seine Version', async ({ page, request }) => {
	const { version } = (await (await request.get('/api/v1/about')).json()) as { version: string };
	await page.goto('/');
	await page.locator('summary').filter({ hasText: 'Admin' }).click();
	await page.getByRole('link', { name: 'Über Racklore' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Über Racklore' })).toBeVisible();
	await expect(page.getByRole('main').getByText(version.replace(/^v(?=\d)/, ''))).toBeVisible();
	await expect(page.getByRole('link', { name: 'GitHub' })).toHaveAttribute('href', 'https://github.com/MHabachia/racklore');
	await expect(page.getByText('SvelteKit, Svelte, TypeScript')).toBeVisible();
	await expect(page.getByRole('checkbox', { name: 'Täglich automatisch suchen' })).not.toBeChecked();
});

for (const theme of ['dark', 'light'] as const)
	test(`Update gefunden: Befehle, Link und Hinweis auf der Übersicht (${theme})`, async ({ page }) => {
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		await fakeAbout(page, {}, { newer });
		await page.goto('/about');
		await expect(page.getByText('Bisher wurde nicht gesucht.')).toBeVisible();
		await search(page);
		await expect(page.getByText('Racklore 0.1.0-beta.12 ist verfügbar')).toBeVisible();
		await expect(page.getByRole('link', { name: 'Änderungen lesen' })).toHaveAttribute('href', 'https://github.com/MHabachia/racklore/releases/tag/v0.1.0-beta.12');
		await expect(page.getByText('docker compose pull', { exact: true })).toBeVisible();
		await accessible(page);
		await page.goto('/');
		await page.getByRole('main').getByRole('link', { name: 'Racklore 0.1.0-beta.12 ist verfügbar' }).click();
		await expect(page).toHaveURL(/\/about$/);
	});

test('Aktuell, gescheitert und der Schalter', async ({ page }) => {
	await fakeAbout(page, {});
	await page.goto('/about');
	await search(page);
	await expect(page.getByText('Racklore ist aktuell.')).toBeVisible();
	await page.getByRole('checkbox', { name: 'Täglich automatisch suchen' }).check();
	await page.reload();
	await expect(page.getByRole('checkbox', { name: 'Täglich automatisch suchen' })).toBeChecked();
	await page.goto('/');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	await expect(page.getByText(/ist verfügbar/)).toHaveCount(0);

	// Scheitert die Suche, bleibt Bekanntes stehen.
	await fakeAbout(page, { newer }, { error: 'rate_limited' });
	await page.goto('/about');
	await search(page);
	await expect(page.getByText(/^Suche gescheitert: GitHub nimmt gerade keine weiteren Abfragen an/)).toBeVisible();
	await expect(page.getByText('Racklore 0.1.0-beta.12 ist verfügbar')).toBeVisible();

	// Lässt sich der Schalter nicht speichern, springt er zurück.
	await page.route('**/api/v1/updates', (r) => r.fulfill({ status: 500, json: { status: 500 } }));
	await page.getByRole('checkbox', { name: 'Täglich automatisch suchen' }).click();
	await expect(page.getByRole('alert')).toBeVisible();
	await expect(page.getByRole('checkbox', { name: 'Täglich automatisch suchen' })).not.toBeChecked();
});

test('Ohne Verwaltungsrecht: Version, aber keine Suche. Handy ohne seitliches Rollen', async ({ page }) => {
	await page.setViewportSize({ width: 360, height: 780 });
	await fakeAbout(page, null);
	await page.goto('/about');
	await expect(page.getByText('0.1.0-beta.11')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Nach Updates suchen' })).toHaveCount(0);
	await fakeAbout(page, { newer });
	await page.goto('/about');
	await expect(page.getByText('docker compose pull', { exact: true })).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
	await accessible(page);
});
