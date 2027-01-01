import { readFile } from 'node:fs/promises';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
async function create(api: APIRequestContext, entry: object): Promise<string> {
	const res = await api.post('/api/v1/entries', { data: { parentId: '', status: '', body: '', tags: [], fields: {}, interfaces: [], ports: [], ...entry } });
	expect(res.ok(), await res.text()).toBe(true);
	return ((await res.json()) as { id: string }).id;
}
const accessible = async (page: Page) =>
	expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);

const HOUR = 3_600_000;
/** 90 Tage Verlauf lassen sich nicht abwarten, deshalb kommen sie hier vorgefertigt. Die Berechnung prüfen die Servertests. */
async function fakeHistory(page: Page, id: string, title: string) {
	const now = Math.floor(Date.now() / HOUR) * HOUR;
	const hours = Array.from({ length: 60 * 24 }, (_, i) => {
		const down = i >= 72 && i < 75;
		return { at: new Date(now - i * HOUR).toISOString(), checks: 12, failed: down ? 12 : 0, latencyMs: down ? 0 : 20 + (i % 24), maxMs: 80, upS: down ? 0 : 3600, downS: down ? 3600 : 0 };
	}).reverse();
	await page.route(`**/api/v1/entries/${id}/check/history`, (r) => r.fulfill({ json: {
		hours, uptime: { day: 1, week: 0.98214, month: 0.99583, quarter: 0.99999 },
		outages: [{ began: new Date(now - 74 * HOUR).toISOString(), ended: new Date(now - 71 * HOUR).toISOString(), reason: 'timeout' }]
	} }));
	await page.route('**/api/v1/checks', (r) => r.fulfill({ json: { checks: [{
		entryId: id, title, slug: 'x', typeId: 'host', state: 'up', since: new Date(now - 71 * HOUR).toISOString(), checkedAt: new Date(now).toISOString(), latencyMs: 21, error: '', kind: 'http', enabled: true,
		uptime: 0.99583, certExpires: new Date(Date.now() + 5 * 24 * HOUR).toISOString(), certWarning: true, config: { kind: 'http', target: 'https://nas.lan', interval: 300, insecure: false, enabled: true }
	}] } }));
}

for (const theme of ['dark', 'light'] as const)
	test(`Verlauf und Zertifikat am Eintrag und unter Prüfungen (${theme})`, async ({ page, request }) => {
		const title = unique('verlauf');
		const id = await create(request, { typeId: 'host', title });
		await fakeHistory(page, id, title);
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		await page.goto(`/e/${id}`);
		const chart = page.getByRole('img', { name: /^Verfügbarkeit je Tag über 90 Tage, insgesamt 99,99/ });
		await expect(chart).toBeVisible();
		await expect(chart.locator('rect')).toHaveCount(90);
		await expect(page.getByText(/^Zertifikat läuft bald ab/)).toBeVisible();
		await expect(page.getByText('3 Std. · Keine Antwort innerhalb von 10 Sekunden')).toBeVisible();
		await page.getByText('Werte je Tag').click();
		await expect(page.getByRole('row').filter({ hasText: 'ms' }).first()).toContainText('100');
		await accessible(page);

		await page.goto('/checks');
		const row = page.getByRole('listitem').filter({ hasText: title });
		await expect(row).toContainText(/99,58.% in 30 Tagen/);
		await expect(row).toContainText('Zertifikat läuft bald ab');
	});

test('Ein neuer Check erklärt, dass der Verlauf erst beginnt, und warnt vor dem Verlust', async ({ page, request }) => {
	const id = await create(request, { typeId: 'host', title: unique('neu') });
	const res = await request.put(`/api/v1/entries/${id}/check`, { data: { kind: 'tcp', target: '127.0.0.1:1', interval: 3600, insecure: false, enabled: false } });
	expect(res.ok()).toBe(true);
	await page.goto(`/e/${id}`);
	await expect(page.getByText('Der Verlauf beginnt mit den nächsten Prüfungen.')).toBeVisible();
	await page.getByLabel('Aktionen: Erreichbarkeit').click();
	await page.getByRole('button', { name: 'Bearbeiten', exact: true }).last().click();
	await expect(page.getByText('Ein neues Ziel und das Entfernen löschen den bisherigen Verlauf.')).toBeVisible();
});

test('Spalten wählen, speichern und als CSV mitnehmen', async ({ page, request }) => {
	const name = unique('spalten');
	await create(request, { typeId: 'host', title: name, status: 'active', fields: { cpu: 'Ryzen' } });
	await page.goto(`/views?as=table&type=host&text=${name}`);
	const heads = page.getByRole('columnheader');
	await expect(heads.filter({ hasText: 'CPU' })).toBeVisible();
	await expect(heads.filter({ hasText: 'RAM' })).toHaveCount(0);

	await page.getByLabel('Spalten auswählen').click();
	await page.getByRole('checkbox', { name: 'Spalte RAM' }).check(); // leer, aber ausdrücklich gewählt
	await page.getByRole('checkbox', { name: 'Spalte Schlagworte' }).uncheck();
	await page.getByRole('checkbox', { name: 'Spalte Ordner' }).check();
	await expect(heads.filter({ hasText: 'RAM' })).toBeVisible();
	await expect(heads.filter({ hasText: 'Ordner' })).toBeVisible();
	await expect(heads.filter({ hasText: 'Schlagworte' })).toHaveCount(0);
	await accessible(page);
	await page.keyboard.press('Escape');

	await page.getByRole('button', { name: 'Ansicht speichern' }).click();
	await page.getByRole('textbox', { name: 'Name der Ansicht' }).fill(name);
	await page.getByRole('button', { name: 'Speichern', exact: true }).click();
	await expect(page).toHaveURL(/view=/);
	await page.reload();
	await expect(heads.filter({ hasText: 'RAM' })).toBeVisible();

	await page.getByLabel('Als CSV herunterladen').click();
	const file = page.waitForEvent('download');
	await page.getByRole('link', { name: 'Semikolon' }).click();
	const [head, row] = (await readFile(await (await file).path(), 'utf8')).split('\r\n');
	expect(head).toBe('\uFEFFTitel;Status;Ordner;IP-Adressen;Ports;CPU;RAM;Geändert (UTC)');
	expect(row).toContain(`${name};Aktiv;;;;Ryzen;;`);

	await page.getByLabel('Spalten auswählen').click();
	await page.getByRole('button', { name: 'Vorgabe' }).click();
	await expect(heads.filter({ hasText: 'RAM' })).toHaveCount(0);
});

test('Tabelle auf dem Handy: alles ohne seitliches Rollen, Auswahl und Direktbearbeitung bleiben', async ({ page, request }) => {
	const name = unique('handy');
	await create(request, { typeId: 'host', title: name, status: 'active', fields: { cpu: 'Ryzen 9 5950X' }, interfaces: [{ name: 'eth0', mac: '', addresses: ['10.9.1.2'] }] });
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto(`/views?as=table&type=host&text=${name}`);
	const table = page.getByRole('region', { name: 'Tabelle' });
	await expect(table.getByText('10.9.1.2')).toBeInViewport();
	await expect(table.getByText('Ryzen 9 5950X')).toBeInViewport();
	expect(await table.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
	expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
	await accessible(page);
	await table.getByTitle(`Status von „${name}“ ändern`).click();
	await expect(page.getByRole('dialog')).toBeVisible();
	await page.keyboard.press('Escape');
	await table.getByRole('checkbox', { name: new RegExp(name) }).check();
	await expect(page.getByText(/1 ausgewählt/)).toBeVisible();
});
