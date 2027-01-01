import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const accessible = async (page: Page) =>
	expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);

/** Der Stand gilt für alle Administratoren. Damit andere Tests ihn nicht sehen, bleibt er hier im Browser; das Berechnen prüfen die Servertests. */
async function fakeSteps(page: Page, start: object) {
	const state = { shown: true, outboundAllow: [] as string[], source: false, entries: false, network: false, backup: false, sameDevice: true, channel: false, ...start };
	await page.route('**/api/v1/getting-started', async (route) => {
		if (route.request().method() === 'PUT') {
			state.shown = (route.request().postDataJSON() as { shown: boolean }).shown;
			await route.fulfill({ status: 204 });
		} else await route.fulfill({ json: state });
	});
	return state;
}
const empty = (page: Page) => page.route('**/api/v1/tree', (r) => r.fulfill({ json: { nodes: [], canEditRoot: true } }));
const card = (page: Page) => page.getByRole('region', { name: 'Erste Schritte' });

for (const theme of ['dark', 'light'] as const)
	test(`Frisch eingerichtet: Karte statt Begrüßung (${theme})`, async ({ page }) => {
		await fakeSteps(page, {});
		await empty(page);
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		await page.goto('/');
		await expect(card(page).getByText('0 von 5 erledigt')).toBeVisible();
		await expect(page.getByRole('heading', { name: 'Fang mit deinem ersten Gerät an' })).toHaveCount(0);
		await expect(card(page).getByText(/^RACKLORE_OUTBOUND_ALLOW=/)).toBeVisible();
		await expect(card(page).getByRole('heading', { name: 'Netz anlegen – offen' })).toBeVisible();
		await accessible(page);
	});

test('Haken und Knöpfe folgen dem Stand', async ({ page }) => {
	await fakeSteps(page, { outboundAllow: ['10.0.10.0/24', '10.0.20.0/24'], source: true, network: true });
	await page.goto('/');
	await expect(card(page).getByText('3 von 5 erledigt')).toBeVisible();
	await expect(card(page).getByText('10.0.10.0/24, 10.0.20.0/24')).toBeVisible();
	await expect(card(page).getByText(/RACKLORE_OUTBOUND_ALLOW=/)).toHaveCount(0);
	await expect(card(page).getByRole('link', { name: 'Gefunden' })).toBeVisible();
	await expect(card(page).getByRole('button', { name: 'Netz anlegen' })).toHaveCount(0);
	await expect(card(page).getByText('Backups und Daten liegen auf demselben Datenträger.')).toBeVisible();
	await expect(page.getByRole('region', { name: 'Was wo läuft' })).toBeVisible(); // die Übersicht bleibt darunter
});

test('Ausblenden und über die Befehlspalette zurückholen', async ({ page }) => {
	await fakeSteps(page, {});
	await page.goto('/');
	await card(page).getByRole('button', { name: 'Ausblenden' }).click();
	await expect(card(page)).toHaveCount(0);
	await expect(page.getByRole('status').filter({ hasText: 'Ausgeblendet.' })).toBeVisible();
	await page.goto('/checks');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	await page.keyboard.press('ControlOrMeta+k');
	await page.keyboard.type('Erste Schritte');
	await page.getByRole('option', { name: 'Erste Schritte', exact: true }).click();
	await expect(card(page)).toBeVisible();
});

test('Handy: Karte ohne seitliches Rollen, Dialoge öffnen sich', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 800 });
	await fakeSteps(page, {});
	await empty(page);
	await page.goto('/');
	await expect(card(page)).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
	const dialog = page.getByRole('dialog');
	await card(page).getByRole('button', { name: 'Quelle verbinden' }).click();
	await expect(dialog.getByRole('radio', { name: 'Proxmox VE' })).toBeVisible();
	await dialog.getByRole('button', { name: 'Abbrechen' }).click();
	await card(page).getByRole('button', { name: 'Netz anlegen' }).click();
	await expect(dialog.getByRole('combobox', { name: 'Typ' })).toHaveValue('network');
	await dialog.getByRole('button', { name: 'Abbrechen' }).click();
	await card(page).getByRole('button', { name: 'Meldung einrichten' }).click();
	await expect(dialog.getByRole('radio', { name: 'ntfy' })).toBeChecked();
	await accessible(page);
});

test('Meldung im gesperrten Netz: Testmeldung nennt die fertige Zeile', async ({ page, request }) => {
	await fakeSteps(page, { outboundAllow: ['172.31.250.2/32'] });
	await page.goto('/');
	await card(page).getByRole('button', { name: 'Meldung einrichten' }).click();
	const dialog = page.getByRole('dialog');
	const name = `Gesperrt ${Date.now().toString(36)}`;
	await dialog.getByLabel('Name').fill(name);
	await dialog.getByLabel('Adresse').fill('http://10.99.7.3/thema');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(card(page).getByText(/^Testmeldung: Ziel nicht freigegeben/)).toBeVisible();
	await expect(card(page).getByText('RACKLORE_OUTBOUND_ALLOW=172.31.250.2/32,10.99.7.0/24')).toBeVisible();
	const { webhooks } = (await (await request.get('/api/v1/webhooks')).json()) as { webhooks: { id: string; name: string }[] };
	await request.delete(`/api/v1/webhooks/${webhooks.find((w) => w.name === name)!.id}`);
});

test('Gesperrte Quelle und gesperrter Check erklären die Freigabe', async ({ page, request }) => {
	await fakeSteps(page, { shown: false });
	await page.goto('/admin/sources');
	await page.getByRole('button', { name: 'Quelle einrichten' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByRole('radio', { name: 'Docker' }).check();
	await dialog.getByLabel('Adresse').fill('http://10.99.7.3:2375');
	await dialog.getByLabel('IP des Docker-Hosts').fill('10.99.7.3');
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect(dialog.getByText('RACKLORE_OUTBOUND_ALLOW=10.99.7.0/24')).toBeVisible();

	const { nodes } = (await (await request.get('/api/v1/tree')).json()) as { nodes: { id: string; title: string }[] };
	await page.goto(`/e/${nodes.find((n) => n.title === 'pve-02')!.id}`);
	await page.getByLabel('Aktionen: Erreichbarkeit').click();
	await page.getByRole('button', { name: 'Einrichten' }).click();
	await dialog.getByLabel('Ziel').fill('10.99.7.3');
	await dialog.getByRole('button', { name: /testen|prüfen/i }).click();
	await expect(dialog.getByText('RACKLORE_OUTBOUND_ALLOW=10.99.7.0/24')).toBeVisible();
});

test('Quelle verbinden: erst der Fehler mit Erklärung, dann weiter zu „Gefunden“', async ({ page }) => {
	const state = await fakeSteps(page, {});
	const source = { id: 'q1', kind: 'docker', name: 'Docker', urls: ['http://10.99.7.3:2375'], fingerprints: [], interval: 900, hints: [], count: 0, hasToken: false, address: '10.99.7.3', running: false, error: 'blocked' };
	let asked = 0;
	await page.route('**/api/v1/sources', (r) => r.fulfill({ json: r.request().method() === 'POST' ? source : { sources: [{ ...source, running: ++asked === 1 }] } }));
	await page.route('**/api/v1/sources/q1/scan', (r) => r.fulfill({ status: 202 }));
	const connect = async () => {
		await card(page).getByRole('button', { name: 'Quelle verbinden' }).click();
		await page.getByRole('dialog').getByRole('radio', { name: 'Docker' }).check();
		await page.getByRole('dialog').getByRole('button', { name: 'Speichern' }).click();
	};
	await page.goto('/');
	await connect();
	await expect(card(page).getByText('„Docker“ wird gelesen')).toBeVisible();
	await expect(card(page).getByText(/Letzter Versuch gescheitert: Ziel nicht freigegeben/)).toBeVisible();
	await expect(card(page).getByText('RACKLORE_OUTBOUND_ALLOW=10.99.7.0/24')).toBeVisible();
	expect(asked).toBe(2);

	source.error = '';
	state.source = true;
	await connect();
	await expect(page).toHaveURL(/\/found$/);
});
