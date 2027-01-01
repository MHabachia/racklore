import { readFile } from 'node:fs/promises';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Download } from '@playwright/test';

const unique = (name: string) => `${name}${Date.now().toString(36)}${Math.floor(Math.random() * 1e4)}`;
interface Entry { typeId: string; title: string; body?: string; status?: string; tags?: string[]; fields?: Record<string, string>; interfaces?: object[] }
async function create(api: APIRequestContext, entry: Entry): Promise<string> {
	const res = await api.post('/api/v1/entries', { data: { parentId: '', status: '', body: '', fields: {}, interfaces: [], ports: [], ...entry } });
	expect(res.ok(), await res.text()).toBe(true);
	return ((await res.json()) as { id: string }).id;
}
const read = async (file: Download) => readFile(await file.path(), 'utf8');

test('Handbuch: Kapitel wählen und als Markdown mitnehmen', async ({ page, request }) => {
	const host = unique('notfall-host');
	const book = unique('Runbook');
	await create(request, { typeId: 'host', title: host, status: 'active', fields: { serial: 'SN-4711' }, interfaces: [{ name: 'eth0', mac: '02:00:00:aa:bb:cc', addresses: ['10.9.8.7'] }] });
	await create(request, { typeId: 'runbook', title: book, body: '# Erste Schritte\n\n```sh\n# bleibt Kommentar\n```' });

	await page.goto('/');
	await page.getByRole('link', { name: 'Notfall-Handbuch' }).click();
	const row = page.getByRole('region', { name: 'Geräte und Hosts' }).getByRole('row').filter({ hasText: host });
	await expect(row).toContainText('10.9.8.7');
	await expect(row).not.toContainText('SN-4711');
	await expect(row).not.toContainText('02:00:00:aa:bb:cc');
	await expect(page.getByRole('img', { name: /^Netzplan/ })).toBeVisible();
	await expect(page.getByRole('row').filter({ hasText: 'sw-core' }).first()).toBeVisible();

	await page.getByLabel('MAC-Adressen und Seriennummern').check();
	await expect(row).toContainText('SN-4711');
	await expect(row).toContainText('02:00:00:aa:bb:cc');

	await page.getByRole('checkbox', { name: 'Netzplan' }).uncheck();
	await expect(page.getByRole('img', { name: /^Netzplan/ })).toHaveCount(0);
	const file = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Als Markdown herunterladen' }).click();
	expect((await file).suggestedFilename()).toMatch(/^notfall-handbuch-\d{4}-\d\d-\d\d\.md$/);
	const text = await read(await file);
	expect(text).toMatch(/^# Notfall-Handbuch\n/);
	expect(text).toContain('## Startreihenfolge');
	expect(text).not.toContain('## Netzplan');
	expect(text).toContain(`### ${book}\n\n#### Erste Schritte\n\n\`\`\`sh\n# bleibt Kommentar`);
	expect(text).toContain('SN-4711');
	expect(text).not.toMatch(/undefined|NaN|\[object/);
});

test('Handbuch: Einträge mit Schlagwort dazunehmen, vor Passwörtern warnen', async ({ page, request }) => {
	const [tag, title] = [unique('notfall'), unique('Zugang')];
	await create(request, { typeId: 'note', title, tags: [tag], body: 'password: Xk93jfLq02mZ' });
	await page.goto('/print/handbook');
	await expect(page.getByRole('heading', { name: 'Anleitungen' })).toBeVisible();
	await expect(page.getByRole('heading', { name: title })).toHaveCount(0);
	await page.getByLabel('Weitere Einträge mit Schlagwort').selectOption(tag);
	await expect(page.getByRole('heading', { name: title })).toBeVisible();
	await expect(page.getByRole('alert')).toContainText(title);
	await page.getByRole('checkbox', { name: 'Anleitungen' }).uncheck();
	await expect(page.getByRole('alert')).toHaveCount(0);
	await expect(page.getByRole('heading', { name: title })).toHaveCount(0);
});

test('Tabelle als CSV: alle Treffer des Filters, Trennzeichen wählbar', async ({ page, request }) => {
	const name = unique('csv');
	for (const n of ['a', 'b']) await create(request, { typeId: 'device', title: `${name}-${n}`, fields: { model: 'Meyer; Söhne' } });
	await page.goto(`/views?as=table&type=device&text=${name}`);
	await expect(page.getByText('Einträge: 2', { exact: true })).toBeVisible();
	const save = async (separator: string) => {
		await page.getByLabel('Als CSV herunterladen').click();
		const file = page.waitForEvent('download');
		await page.getByRole('link', { name: separator }).click();
		return file;
	};
	const file = await save('Semikolon');
	expect(file.suggestedFilename()).toMatch(/^racklore-.*\.csv$/);
	const lines = (await read(file)).trimEnd().split('\r\n');
	expect(lines).toHaveLength(3);
	expect(lines[0]).toMatch(/^\uFEFFTitel;Typ;Status;/);
	expect(lines[1]).toContain(`${name}-a;`);
	expect(lines[1]).toContain('"Meyer; Söhne"');
	expect((await read(await save('Komma'))).split('\r\n')[0]).toContain('Titel,Typ,Status,');
	await page.goto('/views?as=cards');
	await expect(page.getByLabel('Als CSV herunterladen')).toHaveCount(0);
});

test('Handbuch auf Englisch', async ({ page }) => {
	await page.addInitScript(() => localStorage.setItem('PARAGLIDE_LOCALE', 'en'));
	await page.goto('/print/handbook');
	await expect(page.getByRole('heading', { name: 'Emergency handbook' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Start-up order' })).toBeVisible();
});

for (const theme of ['dark', 'light'] as const)
	test(`Handbuch und CSV-Menü sind barrierefrei (${theme})`, async ({ page }) => {
		await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
		const check = async () => expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()).violations.map((v) => `${v.id}: ${v.nodes[0]?.html.slice(0, 200)}`)).toEqual([]);
		await page.goto('/print/handbook');
		await expect(page.getByRole('img', { name: /^Netzplan/ })).toBeVisible();
		await check();
		await page.goto('/views?as=table');
		await page.getByLabel('Als CSV herunterladen').click();
		await check();
	});
