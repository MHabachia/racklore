import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
interface Station { id: string; title: string; status: string; deviceType: string }
interface Link { id: string; relation: boolean; a: { entryId: string }; b: { entryId: string } }
type Positions = { id: string; x: number; y: number }[];

async function create(api: APIRequestContext, title: string, device = 'switch') {
	const res = await api.post('/api/v1/entries', { data: { parentId: '', typeId: 'device', title, status: 'active', body: '', fields: { device_type: device }, interfaces: [], ports: [] } });
	expect(res.ok()).toBe(true);
	return ((await res.json()) as { id: string }).id;
}
const topology = async (api: APIRequestContext) => (await (await api.get('/api/v1/topology')).json()) as { stations: Station[]; links: Link[] };
const station = (page: Page, title: string) => page.getByRole('button', { name: new RegExp(`^${title},`) });
const undo = (page: Page) => page.getByRole('button', { name: 'Anordnung zurücknehmen' });
const redo = (page: Page) => page.getByRole('button', { name: 'Anordnung wiederholen' });

/** Nur die eigenen Geräte im Plan. Die Anordnung bleibt im Test, denn sie gehört dem Konto und damit allen Tests gemeinsam. */
async function own(page: Page, mark: string) {
	const saves: Positions[] = [];
	await page.route('**/api/v1/topology', async (route) => {
		const res = await route.fetch();
		const body = (await res.json()) as { stations: (Station & { x?: number; y?: number })[]; links: Link[] };
		const stations = body.stations.filter((s) => s.title.includes(mark)).map((s) => ({ ...s, x: undefined, y: undefined }));
		const ids = new Set(stations.map((s) => s.id));
		await route.fulfill({ response: res, json: { ...body, stations, links: body.links.filter((l) => ids.has(l.a.entryId) && ids.has(l.b.entryId)) } });
	});
	await page.route('**/api/v1/graph/positions', async (route) => {
		saves.push((route.request().postDataJSON() as { positions: Positions }).positions);
		await route.fulfill({ status: 204 });
	});
	return saves;
}
async function three(page: Page, api: APIRequestContext) {
	const mark = unique('m');
	const names = ['a', 'b', 'c'].map((n) => `${n}-${mark}`);
	const ids: string[] = [];
	for (const n of names) ids.push(await create(api, n));
	const saves = await own(page, mark);
	await page.goto('/map/plan');
	await expect(station(page, names[2]!)).toBeVisible();
	return { mark, names, ids, saves };
}
/** Plätze im Plan, unabhängig vom Ausschnitt. */
const places = (page: Page, ids: string[]) =>
	page.evaluate((list) => list.map((id) => document.querySelector(`[data-card="${id}"]`)!.getAttribute('transform')!.match(/-?[\d.]+/g)!.map(Number) as [number, number]), ids);
async function drag(page: Page, title: string, by: [number, number]) {
	const b = (await station(page, title).boundingBox())!;
	const [x, y] = [b.x + b.width / 3, b.y + b.height / 2];
	await page.mouse.move(x, y);
	await page.mouse.down();
	await page.mouse.move(x + by[0], y + by[1], { steps: 5 });
	await page.mouse.up();
}

test('Mehrere auswählen, gemeinsam verschieben, zurück und wieder vor', async ({ page, request }) => {
	const { names, ids, saves } = await three(page, request);
	const start = await places(page, ids);
	await station(page, names[0]!).click();
	await station(page, names[1]!).click({ modifiers: ['Shift'] });
	await expect(page.getByRole('region', { name: '2 ausgewählt' })).toBeVisible();
	await drag(page, names[1]!, [60, 90]);
	const moved = await places(page, ids);
	const way = [moved[0]![0] - start[0]![0], moved[0]![1] - start[0]![1]];
	expect(way[0]).toBeGreaterThan(20);
	expect(way[1]).toBeGreaterThan(40);
	expect([moved[1]![0] - start[1]![0], moved[1]![1] - start[1]![1]]).toEqual(way);
	expect(moved[2]).toEqual(start[2]);
	expect(moved[1]!.map((n) => Math.abs(n % 8))).toEqual([0, 0]);
	await expect.poll(() => saves.at(-1)?.length).toBe(3);

	await page.keyboard.press('ControlOrMeta+z');
	expect(await places(page, ids)).toEqual(start);
	await expect.poll(() => saves.at(-1)).toEqual([]);
	await page.keyboard.press('ControlOrMeta+Shift+z');
	expect(await places(page, ids)).toEqual(moved);
	await undo(page).click();
	await redo(page).click();
	expect(await places(page, ids)).toEqual(moved);

	// „Neu anordnen“ lässt sich zurücknehmen.
	await page.getByRole('button', { name: 'Neu anordnen' }).click();
	expect(await places(page, ids)).toEqual(start);
	await undo(page).click();
	expect(await places(page, ids)).toEqual(moved);

	// Der letzte Stand geht auch beim sofortigen Verlassen nicht verloren.
	await page.getByRole('link', { name: 'Übersicht' }).first().click();
	await expect.poll(() => saves.at(-1)?.length).toBe(3);
});

test('Auswahlrahmen, Tastatur, Ausrichten und Verteilen', async ({ page, request }) => {
	const { names, ids } = await three(page, request);
	const bar = page.getByRole('region', { name: '3 ausgewählt' });
	const box = (await page.locator('svg.plan').boundingBox())!;
	await page.mouse.move(box.x + 70, box.y + 4);
	await page.mouse.down();
	await page.mouse.move(box.x + box.width - 6, box.y + box.height - 70, { steps: 5 });
	await expect(page.locator('rect.band')).toHaveCount(1);
	await page.mouse.up();
	await expect(bar).toBeVisible();
	await expect(page.locator('rect.band')).toHaveCount(0);

	const start = await places(page, ids);
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Alt+ArrowRight');
	expect(await places(page, ids)).toEqual(start.map(([x, y]) => [x + 1, y + 8]));
	await page.keyboard.press('Escape');
	await expect(bar).toHaveCount(0);

	await page.keyboard.press('ControlOrMeta+a');
	await expect(bar).toBeVisible();
	const arrange = async (how: string) => {
		await bar.getByRole('button', { name: 'Anordnen', exact: true }).click();
		await page.getByRole('menuitem', { name: how }).click();
	};
	await arrange('Untereinander');
	const column = await places(page, ids);
	expect(new Set(column.map(([x]) => x)).size).toBe(1);
	expect(new Set(column.map(([, y]) => y)).size).toBe(3);
	await arrange('Senkrecht verteilen');
	const ys = (await places(page, ids)).map(([, y]) => y).sort((a, b) => a - b);
	expect(Math.abs(ys[2]! - 2 * ys[1]! + ys[0]!)).toBeLessThanOrEqual(1);
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

	// Nach dem Rahmen wandert die ganze Auswahl mit, wenn man ein Gerät daraus zieht. Ein Klick ins Leere hebt sie auf.
	const from = await places(page, ids);
	await drag(page, names[1]!, [40, -30]);
	const to = await places(page, ids);
	const way = to.map(([x, y], i) => [x - from[i]![0], y - from[i]![1]].join());
	expect(way[0]).not.toBe('0,0');
	expect(new Set(way).size).toBe(1);
	await page.mouse.click(box.x + box.width - 20, box.y + box.height - 20);
	await expect(bar).toHaveCount(0);
});

/** Ausschnitt des Plans: Verschiebung und Maßstab. */
const view = (page: Page) => page.locator('g[data-world]').evaluate((g) => g.getAttribute('transform')!.match(/-?[\d.]+(e-?\d+)?/g)!.map(Number) as [number, number, number]);

test('Ansicht verschieben und zoomen, ohne dass sich ein Gerät bewegt', async ({ page, request }) => {
	const { names, ids, saves } = await three(page, request);
	const start = await places(page, ids);
	const card = (await station(page, names[0]!).boundingBox())!;
	const [x, y] = [card.x + card.width / 3, card.y + card.height / 2];
	const pull = async () => {
		await page.mouse.move(x, y);
		await page.mouse.down();
		await page.mouse.move(x + 50, y + 40, { steps: 4 });
		await page.mouse.up();
	};
	const near = ([a, b, k]: number[], to: number[]) => [a, b, k].forEach((n, i) => expect(n).toBeCloseTo(to[i]!, 1));
	let [vx, vy, k] = await view(page);

	await page.mouse.move(x, y);
	await page.mouse.wheel(30, 50);
	await expect.poll(async () => (await view(page))[1]).toBeCloseTo(vy - 50, 1);
	near(await view(page), [(vx -= 30), (vy -= 50), k]);

	await page.mouse.click(5, 300); // der Fokus liegt irgendwo auf der Seite
	await page.keyboard.down(' ');
	await pull();
	await page.keyboard.up(' ');
	near(await view(page), [(vx += 50), (vy += 40), k]);

	await page.getByRole('button', { name: 'Ansicht verschieben' }).click();
	await pull();
	near(await view(page), [(vx += 50), (vy += 40), k]);
	await expect(page.getByRole('region', { name: /ausgewählt$/ })).toHaveCount(0);

	await page.keyboard.down('Control');
	await page.mouse.wheel(0, -40);
	await page.keyboard.up('Control');
	await expect.poll(async () => (await view(page))[2]).toBeGreaterThan(k);
	expect(await places(page, ids)).toEqual(start);
	expect(saves).toHaveLength(0);

	// Kurz gedrückt ist die Leertaste der Klick auf das Gerät im Fokus.
	await page.getByRole('button', { name: 'Auswählen', exact: true }).click();
	await station(page, names[2]!).press(' ');
	await expect(station(page, names[2]!)).toHaveAttribute('aria-pressed', 'true');
});

test('Gestalt je Geräteart, LAN, WLAN und VLAN an der Leitung, Legende hebt hervor', async ({ page }) => {
	await page.route('**/api/v1/topology', async (route) => {
		const res = await route.fetch();
		const body = (await res.json()) as { stations: (Station & { role: string })[]; links: Link[]; vlans: unknown[] };
		const make = (id: string, deviceType: string, role = '', vlans: number[] = []) => ({ ...body.stations.find((s) => s.title === 'sw-core')!, id, title: id, deviceType, role, vlans, hosts: [], hops: -1, x: undefined, y: undefined });
		const link = (a: string, b: string, more: object) => ({ ...body.links[0]!, id: `${a}-${b}`, a: { entryId: a, port: '' }, b: { entryId: b, port: '' }, relation: true, note: '', medium: '', untagged: 0, tagged: [], ...more });
		await route.fulfill({ response: res, json: {
			...body, vlans: [{ id: 20, title: 'Zuhause', networkId: '' }, { id: 30, title: 'IoT', networkId: '' }],
			stations: [make('fw', 'firewall', 'router'), make('sw', 'switch', 'switch'), make('ap', 'access_point', 'switch'), make('handy', 'phone', '', [20]), make('pc', '', '', [30])],
			links: [link('fw', 'sw', { relation: false, a: { entryId: 'fw', port: 'igb1' }, untagged: 20, tagged: [30] }), link('ap', 'sw', {}), link('handy', 'ap', { note: 'WLAN' }), link('pc', 'sw', { note: 'LAN 2' })]
		} });
	});
	await page.goto('/map/plan');
	const look = (id: string) => page.locator(`[data-card="${id}"]`);
	for (const [id, is] of [['fw', 'firewall'], ['sw', 'switch'], ['ap', 'ap'], ['handy', 'end'], ['pc', 'end']] as const) await expect(look(id)).toHaveAttribute('data-look', is);
	const wire = (id: string) => page.locator(`g.wire[data-link="${id}"]`);
	await expect(wire('fw-sw')).toHaveClass(/lan/);
	await expect(wire('fw-sw').locator('path')).toHaveCount(2);
	await expect(wire('handy-ap')).toHaveClass(/wifi/);
	await expect(wire('ap-sw')).toHaveClass(/unknown/);
	await expect(page.locator('[data-tag="fw-sw"]')).toHaveText(/igb1\s*20\s*30/);
	await expect(page.locator('[data-tag="pc-sw"]')).toHaveText(/LAN 2\s*30/);

	const panel = page.getByRole('complementary', { name: 'Auswahl und Filter' });
	const vlan = panel.getByRole('button', { name: '30 IoT' });
	await vlan.click();
	await expect(vlan).toHaveAttribute('aria-pressed', 'true');
	await expect(wire('handy-ap')).toHaveAttribute('opacity', '0.15');
	await expect(wire('pc-sw')).toHaveAttribute('opacity', '1');
	await vlan.click();
	await panel.getByRole('button', { name: 'WLAN', exact: true }).click();
	await expect(wire('handy-ap')).toHaveAttribute('opacity', '1');
	await expect(wire('pc-sw')).toHaveAttribute('opacity', '0.15');
	await panel.getByRole('button', { name: 'WLAN', exact: true }).click();
	await panel.getByRole('button', { name: /^Endgerät/ }).click();
	await expect(look('pc')).toHaveAttribute('opacity', '0.16');
	await expect(look('sw')).toHaveAttribute('opacity', '1');
	await panel.getByRole('button', { name: /^Endgerät/ }).click();

	await wire('handy-ap').locator('path').first().dispatchEvent('click');
	await expect(panel.getByText('Vermutlich: WLAN, 20 Zuhause')).toBeVisible();
	await panel.getByRole('button', { name: '1 ohne Geräteart markieren' }).click();
	await expect(page.getByRole('region', { name: '1 ausgewählt' })).toBeVisible();
	await expect(look('pc').getByRole('button')).toHaveAttribute('aria-pressed', 'true');
});

test('Der Hinweis zur Bedienung kommt nur einmal', async ({ page, request }) => {
	await three(page, request);
	await page.getByRole('button', { name: 'Verstanden' }).click();
	await expect(page.getByText('Ziehen auf der freien Fläche')).toHaveCount(0);
	await page.reload();
	await expect(page.locator('[data-station]')).toHaveCount(3);
	await expect(page.getByText('Ziehen auf der freien Fläche')).toHaveCount(0);
});

test('Sammelaktion und mehrere mit einem Gerät verbinden', async ({ page, request }) => {
	const { names, ids } = await three(page, request);
	await page.keyboard.press('ControlOrMeta+a');
	await page.getByRole('button', { name: 'Status setzen' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Status').selectOption('maintenance');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect.poll(async () => (await topology(request)).stations.filter((s) => ids.includes(s.id)).map((s) => s.status)).toEqual(['maintenance', 'maintenance', 'maintenance']);
	// Nach dem Speichern hebt die Leiste die Auswahl auf. Erst danach gilt eine neue.
	await expect(page.getByRole('region', { name: '3 ausgewählt' })).toHaveCount(0);

	await page.keyboard.press('ControlOrMeta+a');
	await station(page, names[0]!).click({ button: 'right' });
	await page.getByRole('menu', { name: '3 ausgewählt' }).getByRole('menuitem', { name: 'Verbinden mit …' }).click();
	await dialog.getByRole('combobox', { name: 'Nach' }).fill(names[2]!);
	await dialog.getByRole('option', { name: names[2]! }).click();
	await expect(dialog.getByText('Neue Verbindungen: 2.')).toBeVisible();
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(dialog).toHaveCount(0);
	const made = async () => (await topology(request)).links.filter((l) => ids.includes(l.a.entryId) || ids.includes(l.b.entryId)).map((l) => [l.relation, [l.a.entryId, l.b.entryId].filter((id) => id !== ids[2])]);
	expect((await made()).sort()).toEqual([[false, [ids[0]]], [false, [ids[1]]]].sort());
	await expect(page.locator('g.wire')).toHaveCount(2);
	await page.getByRole('button', { name: 'Rückgängig', exact: true }).click();
	await expect.poll(made).toEqual([]);
});

test('Gerät im Plan bearbeiten und an einer Stelle neu anlegen', async ({ page, request }) => {
	const { mark, names, ids } = await three(page, request);
	await station(page, names[0]!).click();
	const edit = page.getByRole('group', { name: `„${names[0]}“ bearbeiten` });
	await edit.getByRole('button', { name: 'Umbenennen' }).click();
	const dialog = page.locator('dialog[open]');
	await dialog.getByLabel('Titel').fill(`neu-${mark}`);
	await dialog.getByRole('button', { name: 'Umbenennen' }).click();
	await expect(station(page, `neu-${mark}`)).toBeVisible();
	await page.getByRole('button', { name: 'IP-Adressen', exact: true }).click();
	await page.getByRole('dialog').getByRole('textbox').fill('10.99.1.7');
	await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	await expect.poll(async () => JSON.stringify(((await (await request.get(`/api/v1/entries/${ids[0]}`)).json()) as { interfaces: unknown }).interfaces)).toContain('10.99.1.7');
	await page.getByLabel('Geräteart', { exact: true }).selectOption({ label: 'Router' });
	await expect.poll(async () => (await topology(request)).stations.find((s) => s.id === ids[0])!.deviceType).toBe('router');

	// Ein Router steht weiter vorn. Erst wenn der Plan das zeigt, stehen die Plätze fest.
	await expect(page.getByRole('button', { name: `neu-${mark}, Router` })).toBeVisible();
	const before = await places(page, ids);
	const canvas = (await page.locator('svg.plan').boundingBox())!;
	const at = { x: canvas.x + canvas.width - 120, y: canvas.y + 30 };
	await page.mouse.click(at.x, at.y, { button: 'right' });
	await page.getByRole('menuitem', { name: 'Neues Gerät hier …' }).click();
	await dialog.getByLabel('Titel').fill(`dazu-${mark}`);
	await dialog.getByRole('button', { name: 'Anlegen' }).click();
	const fresh = station(page, `dazu-${mark}`);
	await expect(fresh).toBeVisible();
	const box = (await fresh.boundingBox())!;
	expect(Math.hypot(box.x - at.x, box.y - at.y)).toBeLessThan(20);
	expect(await places(page, ids)).toEqual(before);
});

test('Viele Endgeräte stehen gebündelt am Router und lassen sich ausklappen', async ({ page }) => {
	await page.route('**/api/v1/graph/positions', (route) => route.fulfill({ status: 204 }));
	await page.route('**/api/v1/topology', async (route) => {
		const res = await route.fetch();
		const body = (await res.json()) as { stations: { title: string }[]; links: { relation: boolean }[] };
		const sample = body.stations.find((s) => s.title === 'sw-core')!;
		const make = (id: string, role: string) => ({ ...sample, id, title: id, role, hops: -1, hosts: [], x: undefined, y: undefined });
		const ends = Array.from({ length: 120 }, (_, i) => `ende-${i}`);
		const links = ends.map((id) => ({ ...body.links[0]!, id: `l-${id}`, relation: true, a: { entryId: id, port: '' }, b: { entryId: 'box', port: '' } }));
		await route.fulfill({ response: res, json: { ...body, stations: [make('box', 'router'), ...ends.map((id) => make(id, ''))], links } });
	});
	await page.goto('/map/plan');
	await expect(page.locator('[data-station]')).toHaveCount(1);
	const fold = page.getByRole('button', { name: 'Geräte an „box“ ein- oder ausklappen' });
	await expect(fold).toContainText('120 Geräte');
	await fold.click();
	await expect(page.locator('[data-station]')).toHaveCount(121);
	await fold.press('Enter');
	await expect(page.locator('[data-station]')).toHaveCount(1);
	// Die Suche klappt auf, was sie findet.
	await page.getByRole('searchbox', { name: 'Eintrag auf der Karte suchen' }).fill('ende-77');
	await page.keyboard.press('Enter');
	await expect(station(page, 'ende-77')).toHaveAttribute('aria-pressed', 'true');
});

test('Scheitert das Sichern, sagt der Plan es und versucht es auf Klick erneut', async ({ page, request }) => {
	const { names, saves } = await three(page, request);
	await page.route('**/api/v1/graph/positions', (route) => route.fulfill({ status: 500, contentType: 'application/problem+json', json: { status: 500, code: 'internal' } }), { times: 1 });
	await drag(page, names[0]!, [50, 50]);
	await expect(page.getByText('Anordnung geändert, noch nicht gespeichert')).toBeVisible();
	expect(saves).toHaveLength(0);
	await page.getByRole('button', { name: 'Anordnung speichern' }).click();
	await expect(page.getByText('Anordnung gespeichert')).toBeVisible();
	expect(saves).toHaveLength(1);
});

test.describe('mit dem Finger', () => {
	test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true });
	test('Ein Finger verschiebt, mit „Auswählen“ wählt Antippen mehrere', async ({ page, request }) => {
		const { names } = await three(page, request);
		await expect(page.getByRole('button', { name: 'Ansicht verschieben' })).toHaveAttribute('aria-pressed', 'true');
		await expect(page.getByText('Ziehen auf der freien Fläche')).toHaveCount(0);
		const before = await view(page);
		const svg = page.locator('svg.plan');
		const box = (await svg.boundingBox())!;
		const at = (x: number, y: number) => ({ pointerId: 9, pointerType: 'touch', isPrimary: true, button: 0, buttons: 1, clientX: box.x + x, clientY: box.y + y });
		// Ein echter Zeiger lässt sich nicht einfangen, den Rest prüft der Test wie vom Gerät gemeldet.
		await svg.evaluate((el: SVGSVGElement) => (el.setPointerCapture = () => {}));
		await svg.dispatchEvent('pointerdown', at(20, 10));
		await svg.dispatchEvent('pointermove', at(50, 40));
		await svg.dispatchEvent('pointerup', at(50, 40));
		const after = await view(page);
		expect([after[0] - before[0], after[1] - before[1]].map(Math.round)).toEqual([30, 30]);

		await page.getByRole('button', { name: 'Auswählen', exact: true }).tap();
		await station(page, names[0]!).tap();
		await station(page, names[1]!).tap();
		const bar = page.getByRole('region', { name: '2 ausgewählt' });
		await expect(bar).toBeInViewport({ ratio: 1 });
		await expect(bar.getByRole('button', { name: 'Status setzen' })).toBeVisible();
		expect((await new AxeBuilder({ page }).include('.stage').analyze()).violations.filter((v) => v.id === 'color-contrast')).toEqual([]);
		expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
		await station(page, names[0]!).tap();
		await expect(page.getByRole('region', { name: '1 ausgewählt' })).toBeVisible();
	});
});
