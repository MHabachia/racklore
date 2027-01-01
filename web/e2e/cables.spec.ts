import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
async function create(api: APIRequestContext, title: string, typeId = 'device', fields: Record<string, string> = {}): Promise<string> {
	const res = await api.post('/api/v1/entries', { data: { parentId: '', typeId, title, status: 'active', body: '', fields, interfaces: [], ports: [] } });
	expect(res.ok()).toBe(true);
	return ((await res.json()) as { id: string }).id;
}
async function connect(api: APIRequestContext, a: string, b: string, port = '') {
	const res = await api.post('/api/v1/cables', { data: { a: { entryId: a, port }, b: { entryId: b, port: '' }, untagged: 0, tagged: [], medium: '', speed: 0, label: '', note: '' } });
	expect(res.ok()).toBe(true);
	return ((await res.json()) as { id: string }).id;
}
const cables = async (api: APIRequestContext, id: string) => ((await (await api.get(`/api/v1/entries/${id}/cables`)).json()) as { cables: { a: { port: string }; b: { port: string }; tagged: number[]; speed: number }[] }).cables;
async function find(api: APIRequestContext, title: string) {
	const { nodes } = (await (await api.get('/api/v1/tree')).json()) as { nodes: { id: string; title: string }[] };
	return nodes.find((n) => n.title === title)!.id;
}
const undo = (page: Page) => page.getByRole('button', { name: 'Rückgängig', exact: true });
const station = (page: Page, title: string) => page.getByRole('button', { name: new RegExp(`^${title},`) });

test('Kabel am Eintrag anlegen, ändern, löschen und zurückholen', async ({ page, request }) => {
	const [a, b] = [unique('switch'), unique('kamera')];
	const id = await create(request, a, 'device', { device_type: 'switch' });
	await create(request, b);
	await page.goto(`/e/${id}`);
	await page.getByRole('tab', { name: 'Beziehungen' }).click();
	await page.getByRole('button', { name: 'Kabel hinzufügen' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel(`Port an „${a}“`).fill('12');
	await dialog.getByLabel('VLANs mit Tag').fill('quatsch');
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(dialog.getByText('Bitte ausfüllen')).toBeVisible();
	await expect(dialog.getByText('VLAN-IDs zwischen 1 und 4094 erwartet')).toBeVisible();
	await dialog.getByRole('combobox', { name: 'Nach' }).fill(b);
	await dialog.getByRole('option', { name: b }).click();
	await dialog.getByLabel('VLANs mit Tag').fill('20, 30-32');
	await dialog.getByLabel('Tempo').selectOption({ label: '2,5 Gbit/s' });
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(dialog).toHaveCount(0);
	const row = page.getByRole('listitem').filter({ hasText: b }).filter({ hasText: '12' });
	await expect(row).toContainText('mit Tag: 20, 30–32');
	expect(await cables(request, id)).toMatchObject([{ a: { port: '12' }, tagged: [20, 30, 31, 32], speed: 2500 }]);

	const menu = row.locator('summary');
	await menu.click();
	await row.getByRole('button', { name: 'Bearbeiten' }).click();
	await dialog.getByLabel(`Port an „${b}“`).fill('eth0');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(row).toContainText('Port eth0');

	await menu.click();
	await row.getByRole('button', { name: 'Löschen' }).click();
	await expect(page.getByText('Noch kein Kabel eingetragen.')).toBeVisible();
	await undo(page).click();
	await expect.poll(async () => (await cables(request, id)).map((c) => [c.a.port, c.b.port])).toEqual([['12', 'eth0']]);
	await expect(row).toBeVisible();
});

test('Netzplan: auswählen, Weg sehen, Gäste ausklappen, Anordnung speichern', async ({ page, request }) => {
	await page.goto('/map');
	await page.getByRole('link', { name: 'Netzplan' }).click();
	const nas = station(page, 'nas-01');
	await nas.click();
	const panel = page.getByRole('complementary', { name: 'Auswahl und Filter' });
	await expect(panel.getByRole('heading', { name: 'Weg vom Internet' })).toBeVisible();
	for (const hop of ['Glasfaser', 'opnsense', 'sw-core', 'nas-01']) await expect(panel.locator('ol').getByRole('link', { name: hop })).toBeVisible();
	await expect(panel.locator('ol')).toContainText('sw-core Port 5, nas-01 Port eth0');

	await expect(station(page, 'docker-01')).toHaveCount(0);
	await page.getByRole('button', { name: 'Gäste von „pve-01“ ein- oder ausklappen' }).press('Enter');
	await expect(station(page, 'docker-01')).toBeVisible();

	const box = (await nas.boundingBox())!;
	await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
	await page.mouse.down();
	await page.mouse.move(box.x + box.width / 2 + 40, box.y + box.height / 2 + 50, { steps: 5 });
	await page.mouse.up();
	await expect(page.getByText('Anordnung geändert, noch nicht gespeichert')).toBeVisible();
	await page.getByRole('button', { name: 'Anordnung speichern' }).click();
	await expect(page.getByText('Anordnung gespeichert')).toBeVisible();
	const { stations } = (await (await request.get('/api/v1/topology')).json()) as { stations: { title: string; x?: number }[] };
	expect(stations.find((s) => s.title === 'nas-01')!.x).toBeDefined();
	await page.getByRole('button', { name: 'Neu anordnen' }).click();
	await expect.poll(async () => ((await (await request.get('/api/v1/topology')).json()) as { stations: { x?: number }[] }).stations.every((s) => s.x === undefined)).toBe(true);

	const file = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Als SVG' }).click();
	const svg = await (await import('node:fs/promises')).readFile(await (await file).path(), 'utf8');
	expect(svg).toContain('nas-01');
	expect(svg).not.toMatch(/NaN|var\(--|<foreignObject/);
	const png = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Als PNG' }).click();
	expect((await png).suggestedFilename()).toBe('racklore-netzplan.png');
});

test('Ausfall: Switch und einzelnes Kabel', async ({ page, request }) => {
	const [sw, near, far] = [unique('ausfall-sw'), unique('nah'), unique('fern')];
	const router = await find(request, 'opnsense');
	const swId = await create(request, sw, 'device', { device_type: 'switch' });
	const nearId = await create(request, near);
	const farId = await create(request, far);
	await connect(request, router, swId, unique('p'));
	await connect(request, swId, nearId, '1');
	const cable = await connect(request, swId, farId, '2');
	await page.goto(`/map/plan?entry=${swId}`);
	const panel = page.getByRole('complementary', { name: 'Auswahl und Filter' });
	await panel.getByRole('button', { name: 'Was fällt aus?' }).click();
	const impact = panel.locator('section').filter({ hasText: `Wenn „${sw}“ ausfällt` });
	await expect(impact.getByRole('heading', { name: 'Vom Netz getrennt (2)' })).toBeVisible();
	await expect(impact.getByRole('link', { name: near })).toBeVisible();

	await page.goto(`/e/${farId}`);
	await page.getByRole('tab', { name: 'Beziehungen' }).click();
	const row = page.getByRole('listitem').filter({ hasText: sw }).filter({ has: page.locator('summary') });
	await row.locator('summary').click();
	await row.getByRole('link', { name: 'Was, wenn es ausfällt?' }).click();
	await expect(page).toHaveURL(new RegExp(cable));
	await expect(panel.getByRole('heading', { name: 'Vom Netz getrennt (1)' })).toBeVisible();
	await expect(panel.getByRole('link', { name: near })).toHaveCount(0);
});

test('„Verbunden mit“ wird erst auf Klick zum Kabel', async ({ page, request }) => {
	const [a, b] = [unique('quelle'), unique('ziel')];
	const ids = [await create(request, a, 'device', { device_type: 'switch' }), await create(request, b)];
	expect((await request.post('/api/v1/relations', { data: { sourceId: ids[0], targetId: ids[1], type: 'connected_to' } })).ok()).toBe(true);
	expect(await cables(request, ids[0]!)).toEqual([]);
	await page.goto('/map/plan');
	await page.getByRole('button', { name: 'Als Liste' }).click();
	await page.getByRole('button', { name: new RegExp(`^Als Kabel eintragen: (${a} und ${b}|${b} und ${a})$`) }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel(/^Port an „quelle/).fill('7');
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page.getByRole('row').filter({ hasText: a })).toHaveCount(1);
	await expect(page.getByRole('row').filter({ hasText: a })).toContainText('Port 7');
	expect(await cables(request, ids[0]!)).toHaveLength(1);
});

test('Adresse reservieren, Vorschlag überspringt sie, aufheben und zurückholen', async ({ page, request }) => {
	const name = unique('Netz');
	const n = Math.floor(Math.random() * 250);
	await create(request, name, 'network', { cidr: `10.77.${n}.0/24` });
	await page.goto(`/views?as=network&text=${name}`);
	await expect(page.getByText('Nächste freie:').locator('..')).toContainText(`10.77.${n}.1`);
	await page.getByRole('button', { name: 'Adresse reservieren' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByLabel('IP-Adresse')).toHaveValue(`10.77.${n}.1`);
	await dialog.getByLabel('Wofür?').fill('Neuer Drucker');
	await dialog.getByLabel('IP-Adresse').fill('10.78.0.1');
	await dialog.getByRole('button', { name: 'Reservieren' }).click();
	await expect(dialog.getByText('Liegt nicht in diesem Netz')).toBeVisible();
	await dialog.getByLabel('IP-Adresse').fill(`10.77.${n}.1`);
	await dialog.getByRole('button', { name: 'Reservieren' }).click();
	await expect(page.getByRole('listitem').filter({ hasText: 'Neuer Drucker' })).toBeVisible();
	await expect(page.getByText('Nächste freie:').locator('..')).toContainText(`10.77.${n}.2`);
	await page.getByRole('button', { name: `Reservierung von 10.77.${n}.1 aufheben` }).click();
	await expect(page.getByRole('listitem').filter({ hasText: 'Neuer Drucker' })).toHaveCount(0);
	await undo(page).click();
	await expect(page.getByRole('listitem').filter({ hasText: 'Neuer Drucker' })).toBeVisible();
});

test('Startreihenfolge: Netz zuerst, von der Übersicht erreichbar, druckbar', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('link', { name: 'Startreihenfolge' }).click();
	await expect(page.locator('main ol h2').first()).toHaveText('Netzwerk');
	const text = await page.locator('main ol').innerText();
	const order = ['opnsense', 'sw-core', 'nas-01', 'pve-01', 'docker-01', 'immich'].map((t) => text.search(new RegExp(`^${t}$`, 'm')));
	expect(order.every((x) => x >= 0)).toBe(true);
	expect(order).toEqual([...order].sort((x, y) => x - y));
	await page.goto('/print/boot-order');
	await expect(page.getByRole('heading', { name: 'Startreihenfolge' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Drucken' })).toBeVisible();
});

test('Prüfungen melden doppelt belegte Ports', async ({ page, request }) => {
	const sw = unique('doppelt');
	const id = await create(request, sw, 'device', { device_type: 'switch' });
	for (const n of [1, 2]) await connect(request, id, await create(request, `${sw}-${n}`), '9');
	await page.goto('/checks');
	await expect(page.getByRole('listitem').filter({ hasText: 'mehrere Kabel in diesem Port' }).filter({ hasText: sw })).toBeVisible();
	await page.goto(`/e/${id}`);
	await expect(page.getByText('mehrere Kabel in diesem Port:').first()).toBeVisible();
});

for (const theme of ['dark', 'light'] as const)
	test(`Netzplan, Startreihenfolge und Kabel sind barrierefrei (${theme})`, async ({ page, request }) => {
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		const pve = await find(request, 'pve-01');
		const check = async () => expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);
		await page.goto(`/map/plan?entry=${pve}`);
		await expect(page.getByRole('heading', { name: 'Kabel', exact: true })).toBeVisible();
		await check();
		await page.getByRole('button', { name: 'Kabel hinzufügen' }).first().click();
		await check();
		await page.goto('/boot-order');
		await expect(page.locator('main ol')).toBeVisible();
		await check();
	});
