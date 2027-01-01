import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

/** Der Verbindungstest antwortet wie vorgegeben. Zurück kommt, was die Oberfläche gesendet hat. */
async function fakeTry(page: Page, answer: object) {
	const sent: Record<string, unknown>[] = [];
	await page.route('**/api/v1/sources/try', (r) => {
		sent.push(r.request().postDataJSON());
		return r.fulfill({ json: { error: '', version: '', count: 0, hints: [], certificates: [], ...answer } });
	});
	return sent;
}
async function open(page: Page, kind: string) {
	await page.goto('/admin/sources');
	await page.getByRole('button', { name: 'Quelle einrichten' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByRole('radio', { name: kind }).check();
	return dialog;
}

test('FRITZ!Box: Benutzer, Passwort und Auswahl der Geräte', async ({ page }) => {
	const sent = await fakeTry(page, { count: 7, version: '8.02' });
	const dialog = await open(page, 'FRITZ!Box');
	await dialog.getByLabel('Adresse').fill('https://192.168.178.1');
	await dialog.getByLabel('Benutzer der FRITZ!Box').fill('racklore');
	await dialog.getByLabel('Passwort').fill('Käse & Brot');
	await dialog.getByLabel('Verbundene Geräte').selectOption('all');
	await expect(dialog.getByLabel('Standort')).toHaveCount(0);
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect(dialog.getByText('Verbindung klappt. 7 Objekte gefunden, Version 8.02.')).toBeVisible();
	expect(sent).toMatchObject([{ kind: 'fritzbox', name: 'FRITZ!Box', user: 'racklore', token: 'Käse & Brot', clients: 'all', urls: ['https://192.168.178.1'] }]);
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
});

test('OPNsense: DHCP ist abgeschaltet und fehlende Rechte werden benannt', async ({ page }) => {
	const sent = await fakeTry(page, { count: 12, hints: [{ code: 'networks_denied', count: 1 }] });
	const dialog = await open(page, 'OPNsense');
	await dialog.getByLabel('Adresse').fill('https://10.0.0.1');
	await dialog.getByLabel('API-Schlüssel').fill('schluessel');
	await dialog.getByLabel('API-Geheimnis').fill('geheimnis');
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect(dialog.getByText('Verbindung klappt. 12 Objekte gefunden.', { exact: true })).toBeVisible();
	await expect(dialog.getByText(/dem Schlüssel fehlt das Recht „Status: Interfaces“/)).toBeVisible();
	await dialog.getByLabel('Gerätenamen aus DHCP').selectOption('Dnsmasq');
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect.poll(() => sent.length).toBe(2);
	expect(sent[0]).toMatchObject({ kind: 'opnsense', user: 'schluessel', token: 'geheimnis' });
	expect(sent[0]).not.toHaveProperty('dhcp');
	expect(sent[1]).toHaveProperty('dhcp', 'dnsmasq');
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
});

test('Gespeicherte Quelle ohne Benutzer: der Server nennt das Feld', async ({ page }) => {
	const dialog = await open(page, 'FRITZ!Box');
	await dialog.getByLabel('Adresse').fill('https://192.168.178.1');
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	await expect(dialog.getByLabel('Benutzer der FRITZ!Box')).toHaveAttribute('aria-invalid', 'true');
});
