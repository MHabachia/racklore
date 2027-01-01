import { expect, test } from '@playwright/test';
import { admin } from './seed.ts';

test('Anmelden führt zur Übersicht', async ({ browser }) => {
	const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
	const page = await context.newPage();
	await page.goto('/');
	await expect(page).toHaveURL(/\/login/);
	await page.getByLabel('Benutzername').fill(admin.username);
	await page.getByLabel('Passwort', { exact: true }).fill(admin.password);
	await page.getByRole('button', { name: 'Anmelden' }).click();
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	await expect(page.getByRole('tree')).toContainText('Hardware');
	await context.close();
});

test('Eintrag anlegen, bearbeiten und löschen', async ({ page }) => {
	const title = `test-${Date.now()}`;
	await page.goto('/');
	await page.getByRole('button', { name: 'Eintrag', exact: true }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Titel').fill(title);
	await dialog.getByRole('button', { name: 'Eintrag anlegen' }).click();
	await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible();

	await page.getByRole('button', { name: 'Bearbeiten', exact: true }).first().click();
	await page.getByLabel('Status').selectOption('planned');
	await page.getByRole('button', { name: 'Speichern' }).first().click();
	await expect(page.getByRole('article').getByText('Geplant')).toBeVisible();

	await page.getByRole('article').getByLabel('Mehr', { exact: true }).click();
	await page.getByRole('button', { name: 'Löschen' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Löschen' }).click();
	await expect(page).not.toHaveURL(/\/e\//);
});

test('Konflikte und Ausfälle stehen in der Übersicht', async ({ page }) => {
	await page.goto('/');
	const main = page.getByRole('main');
	await expect(main.getByRole('link', { name: /win-test/ }).first()).toBeVisible();
	await expect(main.getByText('9000/tcp')).toBeVisible();
});
