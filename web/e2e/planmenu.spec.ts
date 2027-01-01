import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';

const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
/** Zwei Switches. Sie stehen auch ohne Kabel im Plan. */
async function pair(api: APIRequestContext) {
	const names = [unique('links'), unique('rechts')] as const;
	const ids: string[] = [];
	for (const title of names) {
		const res = await api.post('/api/v1/entries', { data: { parentId: '', typeId: 'device', title, status: 'active', body: '', fields: { device_type: 'switch' }, interfaces: [], ports: [] } });
		expect(res.ok()).toBe(true);
		ids.push(((await res.json()) as { id: string }).id);
	}
	return { names, ids: ids as [string, string] };
}
const relate = async (api: APIRequestContext, [sourceId, targetId]: [string, string]) =>
	expect((await api.post('/api/v1/relations', { data: { sourceId, targetId, type: 'connected_to', note: 'Flur' } })).ok()).toBe(true);
const links = async (api: APIRequestContext, [a, b]: [string, string]) =>
	((await (await api.get('/api/v1/topology')).json()) as { links: { id: string; relation: boolean; note: string; a: { entryId: string; port: string }; b: { entryId: string; port: string } }[] }).links
		.filter((l) => [l.a.entryId, l.b.entryId].sort().join() === [a, b].sort().join());
const station = (page: Page, title: string) => page.getByRole('button', { name: new RegExp(`^${title},`) });
/** Rechtsklick direkt auf ein Element, auch wenn etwas darüber liegt. */
const rightClick = (l: Locator, at: { x: number; y: number }) =>
	l.evaluate((el, p) => el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2, clientX: p.x, clientY: p.y })), at);
const middle = async (l: Locator) => {
	const box = (await l.boundingBox())!;
	return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
};
async function pull(page: Page, from: string, to: Locator) {
	const start = await middle(page.locator(`[data-handle="${from}"]`));
	const end = await middle(to);
	await page.mouse.move(start.x, start.y);
	await page.mouse.down();
	await page.mouse.move((start.x + end.x) / 2, (start.y + end.y) / 2, { steps: 4 });
	await page.mouse.move(end.x, end.y, { steps: 4 });
}

test('Linie ziehen wird zum Kabel', async ({ page, request }) => {
	const { names, ids } = await pair(request);
	await page.goto('/map/plan');
	await expect(station(page, names[1])).toBeVisible();

	// Esc und Loslassen im Leeren legen nichts an und verschieben nichts.
	await pull(page, ids[0], station(page, names[1]));
	await page.keyboard.press('Escape');
	await page.mouse.up();
	await expect(page.getByRole('menu')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Anordnung zurücknehmen' })).toBeDisabled();

	await pull(page, ids[0], station(page, names[1]));
	await expect(station(page, names[1])).toHaveClass(/target/);
	await page.mouse.up();
	await page.getByRole('menu').getByRole('menuitem', { name: 'Als Kabel …' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('combobox', { name: 'Nach' })).toHaveValue(names[1]);
	await dialog.getByLabel(`Port an „${names[0]}“`).fill('7');
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(dialog).toHaveCount(0);
	const made = await links(request, ids);
	expect(made).toHaveLength(1);
	expect(made[0]).toMatchObject({ relation: false, a: { entryId: ids[0], port: '7' } });
	await expect(page.locator(`g.wire[data-link="${made[0]!.id}"]`)).toHaveCount(1);
});

test('Linie ziehen wird zur Beziehung, auch wenn der Plan sie nicht zeichnet', async ({ page, request }) => {
	const { names, ids } = await pair(request);
	await page.goto('/map/plan');
	await pull(page, ids[0], station(page, names[1]));
	await page.mouse.up();
	await page.getByRole('menuitem', { name: 'Als Beziehung …' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Art').selectOption({ label: 'hängt ab von' });
	await dialog.getByRole('button', { name: 'Hinzufügen' }).click();
	await expect(page.getByText('Der Netzplan zeichnet diese Art nicht')).toBeVisible();
	const { relations } = (await (await request.get('/api/v1/graph')).json()) as { relations: { sourceId: string; targetId: string; type: string }[] };
	expect(relations.filter((r) => r.sourceId === ids[0])).toMatchObject([{ targetId: ids[1], type: 'depends_on' }]);
});

test('Rechtsklick: Gerät, Verbindung und freie Fläche', async ({ page, request }) => {
	const { names, ids } = await pair(request);
	await relate(request, ids);
	await page.goto('/map/plan');
	const menu = page.getByRole('menu');
	await station(page, names[0]).click({ button: 'right' });
	await expect(menu).toHaveAccessibleName(names[0]);
	await expect(menu.getByRole('menuitem')).toHaveText(['Öffnen', 'Kabel von hier …', 'Beziehung von hier …', 'Was fällt aus?']);
	expect((await new AxeBuilder({ page }).include('[role=menu]').analyze()).violations).toEqual([]);
	await page.mouse.click(5, 5);
	await expect(menu).toHaveCount(0);

	const [line] = await links(request, ids);
	const wire = page.locator(`path.hit[data-link="${line!.id}"]`);
	const at = await wire.evaluate((el: SVGPathElement) => {
		const p = el.getPointAtLength(el.getTotalLength() / 2).matrixTransform(el.getScreenCTM()!);
		return { x: p.x, y: p.y };
	});
	// Andere Tests zeichnen Kabel, die darüber liegen können. Darum geht das Ereignis direkt an diese Leitung.
	await rightClick(wire, at);
	await expect(menu.getByRole('menuitem')).toHaveText(['Details', 'Als Kabel eintragen', 'Löschen']);
	await menu.getByRole('menuitem', { name: 'Löschen' }).click();
	await expect.poll(() => links(request, ids)).toHaveLength(0);
	await page.getByRole('button', { name: 'Rückgängig', exact: true }).click();
	await expect.poll(async () => (await links(request, ids)).map((l) => [l.relation, l.note])).toEqual([[true, 'Flur']]);

	await rightClick(page.locator('svg.plan'), { x: 400, y: 300 });
	await expect(menu.getByRole('menuitem')).toHaveText(['Neues Gerät hier …', 'Kabel hinzufügen', 'Alles auswählen', 'Alles zeigen', 'Neu anordnen']);
});

test('Menü mit Tastatur und mit dem Finger', async ({ page, request }) => {
	const { names } = await pair(request);
	await page.goto('/map/plan');
	const card = station(page, names[0]);
	const menu = page.getByRole('menu');
	await card.focus();
	await page.keyboard.press('Shift+F10');
	await expect(menu.getByRole('menuitem', { name: 'Öffnen' })).toBeFocused();
	await page.keyboard.press('ArrowUp');
	await expect(menu.getByRole('menuitem', { name: 'Was fällt aus?' })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(card).toBeFocused();
	await page.keyboard.press('Shift+F10');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('Enter');
	await expect(page.getByRole('dialog').getByLabel(`Port an „${names[0]}“`)).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);

	const p = await middle(card);
	const finger = { pointerId: 7, pointerType: 'touch', isPrimary: true, button: 0, clientX: p.x, clientY: p.y };
	await card.dispatchEvent('pointerdown', finger);
	await expect(menu).toHaveAccessibleName(names[0]);
	await card.dispatchEvent('pointerup', finger);
	await expect(menu).toBeVisible();
});

test('Ohne Schreibrecht gibt es keinen Anfasser und nur Ansehen', async ({ page, request }) => {
	const { names, ids } = await pair(request);
	await page.route('**/api/v1/topology', async (route) => {
		const res = await route.fetch();
		const body = (await res.json()) as { stations: { canEdit: boolean }[] };
		for (const s of body.stations) s.canEdit = false;
		await route.fulfill({ response: res, json: body });
	});
	await page.goto('/map/plan');
	await station(page, names[0]).click({ button: 'right' });
	await expect(page.getByRole('menuitem')).toHaveText(['Öffnen', 'Was fällt aus?']);
	await expect(page.locator(`[data-handle="${ids[0]}"]`)).toHaveCount(0);
});

test('„Alles zeigen“ lässt keine Karte unter den Knöpfen verschwinden', async ({ page }) => {
	// Lose Switches füllen die unterste Reihe bis an den linken Rand. Wie viele es braucht, hängt von der Fenstergröße ab.
	let count = 0;
	await page.route('**/api/v1/topology', async (route) => {
		const res = await route.fetch();
		const body = (await res.json()) as { stations: { id: string; title: string }[] };
		const sample = body.stations.find((s) => s.title === 'sw-core')!;
		const stations = Array.from({ length: count }, (_, i) => ({ ...sample, id: `lose-${i}`, title: `lose-${i}`, role: 'switch', hops: -1, hosts: [], x: undefined, y: undefined }));
		await route.fulfill({ response: res, json: { ...body, stations, links: [] } });
	});
	for (count of [12, 24, 40, 60]) {
		await page.goto('/map/plan');
		await expect(page.locator('[data-station]')).toHaveCount(count);
		const covered = await page.evaluate(() => {
			const box = document.querySelector('.zoom')!.getBoundingClientRect();
			return [...document.querySelectorAll('[data-station]')].filter((el) => {
				const b = el.getBoundingClientRect();
				return b.left < box.right && b.right > box.left && b.top < box.bottom && b.bottom > box.top;
			}).length;
		});
		expect(covered, `${count} Geräte`).toBe(0);
	}
	// Wird die Fläche kleiner, passt sich der Plan neu ein, bis jemand den Ausschnitt selbst wählt.
	const scale = () => page.locator('g[data-world]').getAttribute('transform');
	const before = await scale();
	await page.setViewportSize({ width: 1280, height: 640 });
	await expect.poll(scale).not.toBe(before);
	await page.getByRole('button', { name: 'Vergrößern' }).click();
	const chosen = await scale();
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.waitForTimeout(200);
	expect(await scale()).toBe(chosen);
});
