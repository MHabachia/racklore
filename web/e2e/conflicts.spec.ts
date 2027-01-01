import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const accessible = async (page: Page) => expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);

test.describe.configure({ mode: 'serial' }); // die Seite „Prüfungen“ zeigt alle gewollten Konflikte zusammen

/** Zwei eigene Hosts mit derselben Adresse, damit die Konflikte des Beispielbestands für andere Tests stehen bleiben. */
async function sameAddress(request: APIRequestContext, name: string, ip: string) {
	const ids: string[] = [];
	for (const title of [`${name}-a`, `${name}-b`]) {
		const r = await request.post('/api/v1/entries', { data: { parentId: '', typeId: 'host', title, status: 'active', body: '', fields: {}, ports: [], interfaces: [{ name: 'eth0', mac: '', addresses: [ip] }] } });
		expect(r.status()).toBe(201);
		ids.push(((await r.json()) as { id: string }).id);
	}
	return ids;
}
const trash = async (request: APIRequestContext, ids: string[]) => {
	for (const id of ids) expect((await request.delete(`/api/v1/nodes/${id}`)).ok()).toBe(true);
};

for (const [theme, ip] of [['dark', '10.99.1.1'], ['light', '10.99.1.2']] as const)
	test(`Konflikt am Gerät als gewollt markieren und wieder anzeigen (${theme})`, async ({ page, request }) => {
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		const ids = await sameAddress(request, `gewollt-${theme}`, ip);
		await page.goto(`/e/${ids[0]}`);
		const box = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Konflikte' }) }).last();
		const other = box.getByRole('link', { name: `gewollt-${theme}-b` });
		await expect(other).toBeVisible();
		await accessible(page);

		await box.getByRole('button', { name: `Als gewollt markieren: ${ip}` }).click();
		await expect(box.getByText('Als gewollt markiert: 1')).toBeVisible();
		await expect(other).toBeHidden();
		await box.getByRole('button', { name: 'Anzeigen', exact: true }).click();
		await expect(other).toBeVisible();
		await accessible(page);

		await page.goto('/checks');
		await page.getByRole('button', { name: 'Anzeigen', exact: true }).click();
		await page.getByRole('button', { name: `Wieder anzeigen: ${ip}` }).click();
		await expect(page.getByRole('button', { name: `Als gewollt markieren: ${ip}` })).toBeVisible();
		await expect(page.getByText('Als gewollt markiert:')).toBeHidden();
		await trash(request, ids);
	});

test('Auf dem Handy passt die Schaltfläche in die Zeile', async ({ page, request }) => {
	const ids = await sameAddress(request, 'gewollt-handy', '10.99.1.3');
	await page.setViewportSize({ width: 375, height: 800 });
	await page.goto('/checks');
	await expect(page.getByRole('button', { name: 'Als gewollt markieren: 10.99.1.3' })).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
	await trash(request, ids);
});
