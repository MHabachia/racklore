import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

type Entry = Record<string, unknown> & { id: string; revision: number; parentId: string; title: string; status: string; tags: string[]; body: string; fields: Record<string, string>; interfaces: { name: string; mac: string; addresses: string[] }[] };
const base = { parentId: '', typeId: 'vm', status: 'active', body: 'Seite', fields: {}, interfaces: [], ports: [], tags: ['alt'] };
async function create(api: APIRequestContext, title: string, extra: object = {}): Promise<Entry> {
	const res = await api.post('/api/v1/entries', { data: { ...base, title, ...extra } });
	expect(res.ok()).toBe(true);
	return (await res.json()) as Entry;
}
async function folder(api: APIRequestContext, title: string): Promise<string> {
	return ((await (await api.post('/api/v1/folders', { data: { parentId: '', title } })).json()) as { id: string }).id;
}
const read = async (api: APIRequestContext, id: string) => (await (await api.get(`/api/v1/entries/${id}`)).json()) as Entry;
const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
const undo = (page: Page) => page.getByRole('button', { name: 'Rückgängig', exact: true });
const table = (page: Page, prefix: string) => page.goto(`/views?as=table&text=${prefix}`);

test('Löschen und Statuswechsel zurücknehmen', async ({ page, request }) => {
	const name = unique('zurueck');
	const e = await create(request, name);
	await table(page, name);
	const row = page.getByRole('row', { name });
	await row.getByRole('button', { name: /Status von/ }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Offline' }).click();
	await expect(row).toContainText('Offline');
	await undo(page).click();
	await expect(row).toContainText('Aktiv');
	await expect(undo(page)).toHaveCount(0);
	expect((await read(request, e.id)).status).toBe('active');

	await page.goto(`/e/${e.id}`);
	await page.locator('main summary[aria-label="Mehr"]').first().click();
	await page.getByRole('button', { name: 'Löschen' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Löschen' }).click();
	await undo(page).click();
	await expect(page.getByText('Rückgängig gemacht')).toBeVisible();
	expect((await request.get(`/api/v1/entries/${e.id}`)).ok()).toBe(true);
	await expect(page.getByRole('treeitem', { name })).toBeVisible();
});

test('Mehrere Einträge: Verschieben, Schlagworte und Löschen zurücknehmen', async ({ page, request }) => {
	const name = unique('viele');
	const list = [await create(request, `${name}-1`), await create(request, `${name}-2`), await create(request, `${name}-3`)];
	const target = await folder(request, unique('ziel'));
	const order = async () => ((await (await request.get('/api/v1/tree')).json()) as { nodes: Entry[] }).nodes.filter((n) => n.parentId === '' && n.title.startsWith(name)).map((n) => n.title.at(-1)).join('');
	const pick = async () => {
		await page.getByLabel(`„${name}-1“ auswählen`).click();
		await page.getByLabel(`„${name}-2“ auswählen`).click();
	};
	const bar = page.getByRole('region', { name: '2 ausgewählt' });
	const dialog = page.getByRole('dialog');

	await table(page, name);
	await pick();
	await bar.getByRole('button', { name: 'Verschieben' }).click();
	await dialog.getByRole('combobox').selectOption(target);
	await dialog.getByRole('button', { name: 'Verschieben' }).click();
	await expect(undo(page)).toBeVisible();
	expect(await order()).toBe('3');
	await undo(page).click();
	await expect.poll(order).toBe('123');

	await pick();
	await bar.getByRole('button', { name: 'Schlagworte' }).click();
	await dialog.getByLabel('Schlagworte', { exact: true }).fill('neu');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(undo(page)).toBeVisible();
	expect((await read(request, list[0]!.id)).tags).toEqual(['alt', 'neu']);
	await undo(page).click();
	await expect.poll(async () => (await read(request, list[0]!.id)).tags).toEqual(['alt']);

	await pick();
	await bar.getByRole('button', { name: /Papierkorb/ }).click();
	await dialog.getByRole('button', { name: /Papierkorb/ }).click();
	await expect(undo(page)).toBeVisible();
	expect(await order()).toBe('3');
	await undo(page).click();
	await expect.poll(order).toBe('123');
});

test('Fremde Änderung bleibt stehen und wird genannt', async ({ page, request }) => {
	const name = unique('fremd');
	const e = await create(request, name);
	await table(page, name);
	await page.getByRole('row', { name }).getByRole('button', { name: /Status von/ }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Offline' }).click();
	await expect(undo(page)).toBeVisible();
	await request.put(`/api/v1/entries/${e.id}/status`, { data: { status: 'maintenance' } });
	await page.keyboard.press('ControlOrMeta+k');
	await page.getByRole('dialog').getByRole('combobox').fill('rückgängig');
	await page.keyboard.press('Enter');
	await expect(page.getByText(`Nicht alles ließ sich zurücknehmen: ${name}`)).toBeVisible();
	expect((await read(request, e.id)).status).toBe('maintenance');
});

test('Beziehung entfernen und zurückholen', async ({ page, request }) => {
	const name = unique('bez');
	const [vm, host] = [await create(request, name), await create(request, `${name}-host`, { typeId: 'host' })];
	await request.post('/api/v1/relations', { data: { sourceId: vm.id, targetId: host.id, type: 'runs_on', note: 'Knoten 1' } });
	await page.goto(`/e/${vm.id}`);
	await page.getByRole('tab', { name: /Beziehungen/ }).click();
	const line = page.getByRole('tabpanel').getByRole('link', { name: `${name}-host` });
	await expect(line).toBeVisible();
	await page.getByRole('tabpanel').getByRole('button', { name: /Beziehung zu/ }).click();
	await expect(line).toHaveCount(0);
	await undo(page).click();
	await expect(line).toContainText('Knoten 1');
});

test('Duplizieren lässt eindeutige Angaben leer', async ({ page, request }) => {
	const name = unique('dup');
	const host = await create(request, `${name}-host`, { typeId: 'host' });
	const e = await create(request, name, { fields: { os: 'Debian' }, interfaces: [{ name: 'eth0', mac: '02:00:00:00:00:01', addresses: ['10.8.8.8'] }], ports: [{ proto: 'tcp', hostPort: 80, targetPort: 80, bindIp: '10.8.8.8' }] });
	await request.post('/api/v1/relations', { data: { sourceId: e.id, targetId: host.id, type: 'runs_on' } });
	await page.goto(`/e/${e.id}`);
	await page.locator('main summary[aria-label="Mehr"]').first().click();
	await page.getByRole('button', { name: 'Duplizieren' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByLabel('Titel')).toHaveValue(`${name} (Kopie)`);
	await expect(dialog.getByLabel('„läuft auf“ übernehmen')).toBeChecked();
	await dialog.getByLabel('Titel').fill(`${name}-b`);
	await dialog.getByRole('button', { name: 'Duplizieren' }).click();
	await expect(page.getByRole('heading', { level: 1, name: `${name}-b` })).toBeVisible();
	const copy = await read(request, page.url().split('/e/')[1]!.split('/')[0]!);
	expect(copy).toMatchObject({ status: 'planned', body: 'Seite', tags: ['alt'], interfaces: [{ name: 'eth0', mac: '', addresses: [] }], ports: [{ hostPort: 80, bindIp: '' }] });
	expect(copy.fields.os).toBe('Debian');
	const { relations } = (await (await request.get(`/api/v1/graph?root=${copy.id}&depth=1`)).json()) as { relations: { sourceId: string; targetId: string }[] };
	expect(relations).toMatchObject([{ sourceId: copy.id, targetId: host.id }]);
});

test('Backup von Hand und Meldung einrichten', async ({ page }) => {
	await page.goto('/admin/backups');
	await page.getByRole('button', { name: 'Jetzt sichern' }).click();
	await expect(page.getByText(/Letztes Backup:/)).toBeVisible({ timeout: 15_000 });
	await expect(page.getByRole('cell', { name: /^racklore-auto-.*\.tar\.gz$/ }).first()).toBeVisible();

	const name = unique('handy');
	await page.goto('/admin/webhooks');
	await page.getByRole('button', { name: 'Meldung einrichten' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('radio', { name: 'ntfy' })).toBeChecked();
	await dialog.getByLabel('Name').fill(name);
	await dialog.getByLabel('Adresse').fill('https://ntfy.sh/geheim');
	await expect(dialog.getByText(/ntfy\.sh ist öffentlich/)).toBeVisible();
	await dialog.getByLabel('Adresse').fill('https://ntfy.example.org');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(dialog.getByLabel('Adresse')).toHaveAttribute('aria-invalid', 'true');
	await dialog.getByLabel('Adresse').fill('https://ntfy.example.org/homelab');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page.getByText(name)).toBeVisible();
});
