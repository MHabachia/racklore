import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

type Entry = { id: string; icon: string; deviceType: string; fields: Record<string, string> };
async function create(api: APIRequestContext, title: string, typeId: string, extra: object = {}): Promise<Entry> {
	const res = await api.post('/api/v1/entries', { data: { parentId: '', typeId, title, status: 'active', body: '', fields: {}, interfaces: [], ports: [], ...extra } });
	expect(res.ok()).toBe(true);
	return (await res.json()) as Entry;
}
const read = async (api: APIRequestContext, id: string) => (await (await api.get(`/api/v1/entries/${id}`)).json()) as Entry;
const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
const undo = (page: Page) => page.getByRole('button', { name: 'Rückgängig', exact: true });

test('Eigenes Symbol wählen, überall sehen, zurücknehmen und zurücksetzen', async ({ page, request }) => {
	const name = unique('symbol');
	const e = await create(request, name, 'vm');
	await page.goto(`/e/${e.id}`);
	const button = page.getByRole('button', { name: `Symbol von „${name}“ ändern` });
	const inTree = page.getByRole('treeitem', { name }).locator('svg.duo');
	const before = await inTree.innerHTML();
	const choose = async (query: string, option: string) => {
		await button.click();
		const panel = page.getByRole('dialog');
		await panel.getByRole('searchbox', { name: 'Symbol suchen' }).fill(query);
		await panel.getByRole('radio', { name: option }).check({ force: true });
		await panel.getByRole('button', { name: 'Speichern' }).click();
		await expect(panel).toHaveCount(0);
	};
	await choose('überw', 'Überwachung');
	expect((await read(request, e.id)).icon).toBe('gauge');
	const after = await inTree.innerHTML();
	expect(after).not.toBe(before);
	await expect(button.locator('svg.duo')).toHaveCount(1);

	// Bearbeiten und Speichern der Seite lässt das Symbol stehen.
	await page.getByRole('button', { name: 'Bearbeiten', exact: true }).click();
	await page.getByRole('button', { name: 'Speichern' }).click();
	await expect(button).toBeVisible();
	expect((await read(request, e.id)).icon).toBe('gauge');

	await choose('dns', 'DNS');
	await undo(page).click();
	await expect.poll(async () => (await read(request, e.id)).icon).toBe('gauge');
	await choose('', 'Vorgabe des Eintrags');
	expect((await read(request, e.id)).icon).toBe('');
	expect(await inTree.innerHTML()).toBe(before);
});

test('Geräteart für mehrere setzen, danach filtern', async ({ page, request }) => {
	const name = unique('art');
	const device = await create(request, `${name}-1`, 'device');
	const host = await create(request, `${name}-2`, 'host', { fields: { device_type: 'nas', os: 'TrueNAS' } });
	await create(request, `${name}-3`, 'vm');
	await page.goto(`/views?as=table&text=${name}`);
	for (const n of [1, 2, 3]) await page.getByLabel(`„${name}-${n}“ auswählen`).click();
	await page.getByRole('region', { name: '3 ausgewählt' }).getByRole('button', { name: 'Geräteart' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toContainText('Betrifft 2 Einträge');
	await dialog.getByRole('combobox', { name: 'Geräteart' }).selectOption({ label: 'Router' });
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(undo(page)).toBeVisible();
	expect((await read(request, device.id)).deviceType).toBe('router');
	expect((await read(request, host.id)).fields).toMatchObject({ device_type: 'router', os: 'TrueNAS' });
	await undo(page).click();
	await expect.poll(async () => [(await read(request, device.id)).deviceType, (await read(request, host.id)).deviceType]).toEqual(['', 'nas']);

	await page.goto(`/views?as=table&text=${name}&type=host`);
	await page.locator('main summary', { hasText: 'Filter' }).click();
	await page.getByLabel('Feld', { exact: true }).selectOption({ label: 'Geräteart' });
	await page.getByLabel('Geräteart', { exact: true }).selectOption({ label: 'NAS' });
	await expect(page.getByText('Geräteart: NAS')).toBeVisible();
	await expect(page.getByRole('row', { name: `${name}-2` })).toBeVisible();
	await page.getByLabel('Geräteart', { exact: true }).selectOption({ label: 'Router' });
	await expect(page.getByRole('row', { name: `${name}-2` })).toHaveCount(0);
});

test('Symbol für mehrere setzen, Löschen nennt sich Löschen', async ({ page, request }) => {
	const name = unique('gruppe');
	const list = [await create(request, `${name}-1`, 'lxc'), await create(request, `${name}-2`, 'container')];
	await page.goto(`/views?as=table&text=${name}`);
	const pick = async () => { for (const n of [1, 2]) await page.getByLabel(`„${name}-${n}“ auswählen`).click(); };
	const bar = page.getByRole('region', { name: '2 ausgewählt' });
	const dialog = page.getByRole('dialog');
	await pick();
	await expect(bar.getByRole('button', { name: 'Geräteart' })).toHaveCount(0);
	await bar.getByRole('button', { name: 'Symbol' }).click();
	await dialog.getByRole('radio', { name: 'Mail' }).check({ force: true });
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(undo(page)).toBeVisible();
	for (const e of list) expect((await read(request, e.id)).icon).toBe('mail');
	await pick();
	await bar.getByRole('button', { name: 'In den Papierkorb' }).click();
	await dialog.getByRole('button', { name: 'In den Papierkorb' }).click();
	await expect(page.getByText('2 Einträge gelöscht')).toBeVisible();
	await page.goto('/trash');
	await expect(page.getByRole('listitem').filter({ hasText: `${name}-1` })).toBeVisible();
});

for (const theme of ['dark', 'light'] as const)
	test(`Symbolauswahl ist barrierefrei (${theme}) und per Tastatur bedienbar`, async ({ page, request }) => {
		const e = await create(request, unique('tasten'), 'device');
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		await page.goto(`/e/${e.id}`);
		await page.getByRole('button', { name: /^Symbol von/ }).press('Enter');
		await expect(page.getByRole('searchbox', { name: 'Symbol suchen' })).toBeFocused();
		const { violations } = await new AxeBuilder({ page }).include('[role=dialog]').withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
		expect(violations.map((v) => `${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
		await page.keyboard.type('router');
		await page.keyboard.press('Tab');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('Tab');
		await page.keyboard.press('Tab');
		await page.keyboard.press('Enter');
		await expect.poll(async () => (await read(request, e.id)).icon).toBe('router');
	});
