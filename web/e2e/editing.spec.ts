import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

type Entry = { id: string; revision: number; title: string; status: string; tags: string[]; body: string; fields: Record<string, string>; interfaces: { name: string; mac: string; addresses: string[] }[]; ports: unknown[] };

/** Eigene Einträge je Test, damit parallele Läufe sich nicht stören. */
async function create(api: APIRequestContext, prefix: string, count: number): Promise<Entry[]> {
	const list: Entry[] = [];
	for (let i = 1; i <= count; i++) {
		const res = await api.post('/api/v1/entries', { data: { parentId: '', typeId: 'vm', title: `${prefix}-${i}`, status: '', body: 'bleibt', fields: { os: 'Debian' }, interfaces: [], ports: [], tags: ['alt'] } });
		expect(res.ok()).toBe(true);
		list.push((await res.json()) as Entry);
	}
	return list;
}
const read = async (api: APIRequestContext, id: string) => (await (await api.get(`/api/v1/entries/${id}`)).json()) as Entry;
const row = (page: Page, title: string) => page.getByRole('row', { name: title });
const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;

test('Status, Schlagworte und IP direkt in der Tabelle ändern', async ({ page, request }) => {
	const prefix = unique('direkt');
	const [e] = await create(request, prefix, 1);
	await page.goto(`/views?as=table&text=${prefix}`);

	await row(page, e!.title).getByRole('button', { name: /Status von/ }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Wartung' }).click();
	await expect(row(page, e!.title)).toContainText('Wartung');

	await row(page, e!.title).getByRole('button', { name: /Schlagworte von/ }).click();
	await page.getByRole('dialog').getByLabel('Schlagworte', { exact: true }).fill('neu');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect(row(page, e!.title)).toContainText('neu');

	await row(page, e!.title).getByRole('button', { name: /IP-Adressen von/ }).click();
	const ip = page.getByRole('dialog').getByRole('textbox');
	await ip.fill('10.9.9.999');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect(ip).toHaveAttribute('aria-invalid', 'true');
	await ip.fill('10.9.9.9');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect(row(page, e!.title)).toContainText('10.9.9.9');

	const saved = await read(request, e!.id);
	expect(saved).toMatchObject({ status: 'maintenance', tags: ['alt', 'neu'], body: 'bleibt' });
	expect(saved.fields.os).toBe('Debian');
});

test('Direktbearbeitung überschreibt keine fremde Änderung', async ({ page, request }) => {
	const prefix = unique('konflikt');
	const [e] = await create(request, prefix, 1);
	await page.goto(`/views?as=table&text=${prefix}`);
	await row(page, e!.title).getByRole('button', { name: /Schlagworte von/ }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByText('alt')).toBeVisible();

	const now = await read(request, e!.id);
	const other = await request.put(`/api/v1/entries/${e!.id}`, { data: { revision: now.revision, title: now.title, status: now.status, body: 'von anderen', fields: now.fields, interfaces: [], ports: [], tags: ['fremd'] } });
	expect(other.ok()).toBe(true);

	await dialog.getByLabel('Schlagworte', { exact: true }).fill('meins');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(dialog.getByRole('alert')).toContainText('inzwischen geändert');
	await expect(dialog.getByText('fremd')).toBeVisible();
	expect(await read(request, e!.id)).toMatchObject({ body: 'von anderen', tags: ['fremd'] });
});

test('Mehrere Einträge auswählen, ändern und löschen', async ({ page, request }) => {
	const prefix = unique('mehrere');
	const list = await create(request, prefix, 4);
	await page.goto(`/views?as=table&text=${prefix}`);
	await page.getByLabel(`„${prefix}-1“ auswählen`).click();
	await page.getByLabel(`„${prefix}-3“ auswählen`).click({ modifiers: ['Shift'] });
	const bar = page.getByRole('region', { name: '3 ausgewählt' });
	await bar.getByRole('button', { name: 'Status setzen' }).click();
	await page.getByRole('dialog').getByLabel('Status').selectOption('planned');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect(page.getByRole('cell', { name: 'Geplant' })).toHaveCount(3);

	await page.getByLabel('Alle geladenen auswählen').check();
	await page.getByRole('button', { name: 'Schlagworte', exact: true }).click();
	await page.getByRole('dialog').getByLabel('Schlagworte', { exact: true }).fill('gruppe');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect(page.getByRole('cell', { name: 'gruppe' })).toHaveCount(4);
	for (const e of list) expect(await read(request, e.id)).toMatchObject({ tags: ['alt', 'gruppe'], body: 'bleibt' });

	await page.getByLabel('Alle geladenen auswählen').check();
	await page.getByRole('button', { name: 'Verschieben' }).click();
	await page.getByRole('dialog').getByLabel('Ort').selectOption({ label: '\u2003Dokumentation' });
	await page.getByRole('dialog').getByRole('button', { name: 'Verschieben' }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);

	await page.getByLabel('Alle geladenen auswählen').check();
	await page.getByRole('button', { name: 'In den Papierkorb' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'In den Papierkorb' }).click();
	await expect(page.getByText('Kein Eintrag passt zu den Filtern.')).toBeVisible();
});

test('Gescheiterte Einträge werden genannt und bleiben ausgewählt', async ({ page, request }) => {
	const prefix = unique('teils');
	const [, second] = await create(request, prefix, 3);
	await page.route(`**/api/v1/entries/${second!.id}/status`, (r) => r.fulfill({ status: 500, body: '' }));
	await page.goto(`/views?as=table&text=${prefix}`);
	await page.getByLabel('Alle geladenen auswählen').check();
	await page.getByRole('button', { name: 'Status setzen' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	const bar = page.getByRole('region', { name: '1 ausgewählt' });
	await expect(bar.getByRole('alert')).toContainText(`${prefix}-2`);
	await expect(page.getByLabel(`„${prefix}-2“ auswählen`)).toBeChecked();
	await expect(page.getByLabel(`„${prefix}-1“ auswählen`)).not.toBeChecked();
});

test('Filter setzen, als Marke sehen und entfernen', async ({ page }) => {
	await page.goto('/views?as=table');
	await page.locator('summary', { hasText: 'Filter' }).click();
	await page.getByLabel('Typ', { exact: true }).selectOption({ label: 'LXC' });
	await expect(page.getByRole('row', { name: 'adguard' })).toBeVisible();
	await expect(page.getByRole('row', { name: 'pve-01' })).toHaveCount(0);
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'Filter entfernen: Typ: LXC' }).click();
	await expect(page.getByRole('row', { name: 'pve-01' })).toBeVisible();
	await expect(page).not.toHaveURL(/type=/);
});

test('Direktbearbeitung mit der Tastatur auf Englisch', async ({ page, request }) => {
	const prefix = unique('tasten');
	const [e] = await create(request, prefix, 1);
	await page.addInitScript(() => localStorage.setItem('PARAGLIDE_LOCALE', 'en'));
	await page.goto(`/views?as=table&text=${prefix}`);
	await expect(page.locator('html')).toHaveAttribute('lang', 'en');
	const button = row(page, e!.title).getByRole('button').first();
	await button.focus();
	await page.keyboard.press('Enter');
	await expect(page.getByRole('dialog')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(button).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(page.getByRole('dialog').getByRole('button', { pressed: true })).toBeFocused();
	await page.keyboard.press('Tab');
	await page.keyboard.press('Enter');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	expect((await read(request, e!.id)).status).toBe('planned');
});
