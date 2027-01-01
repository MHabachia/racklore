import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';

/** Unter dieser Adresse erreicht Racklore den Rechner, auf dem die Tests laufen. */
const host = process.env.RACKLORE_TEST_HOST ?? '127.0.0.1';
const id = Date.now().toString(36);
const container = (name: string, extra: object = {}) => ({ Id: name, Names: [`/${name}`], Image: 'nginx:1.29', State: 'running', Created: 1, Labels: {}, NetworkSettings: { Networks: {} }, ...extra });

let server: Server;
let containers: object[] = [];
test.beforeAll(async () => {
	server = createServer((req, res) => {
		const path = new URL(req.url ?? '/', 'http://x').pathname;
		const answers: Record<string, unknown> = { '/version': { Version: '29.1.0' }, '/networks': [], '/containers/json': containers };
		res.writeHead(req.method === 'GET' && path in answers ? 200 : 403).end(JSON.stringify(answers[path] ?? {}));
	});
	await new Promise<void>((done) => server.listen(0, '0.0.0.0', done));
});
test.afterAll(() => void server.close());

test('Quelle einrichten, Funde übernehmen, Abweichung und Verschwinden sehen', async ({ page, request }) => {
	test.slow();
	const [web, db, old] = [`web-${id}`, `db-${id}`, `alt-${id}`];
	const ports = (hostPort: number) => ({ Ports: [{ IP: '0.0.0.0', PrivatePort: 80, PublicPort: hostPort, Type: 'tcp' }] });
	containers = [container(web, ports(8081)), container(db), container(old)];

	await page.goto('/admin/sources');
	await page.getByRole('button', { name: 'Quelle einrichten' }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByRole('radio', { name: 'Docker' }).check();
	await dialog.getByLabel('Name').fill(`Docker ${id}`);
	await dialog.getByLabel('Adresse').fill(`http://${host}:${(server.address() as AddressInfo).port}`);
	await dialog.getByLabel('IP des Docker-Hosts').fill('localhost');
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect(dialog.getByLabel('IP des Docker-Hosts')).toHaveAttribute('aria-invalid', 'true');
	await dialog.getByLabel('IP des Docker-Hosts').fill('10.77.0.5');
	await dialog.getByRole('button', { name: 'Verbindung testen' }).click();
	await expect(dialog.getByText('Verbindung klappt. 4 Objekte gefunden, Version 29.1.0.')).toBeVisible();
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await dialog.getByRole('button', { name: 'Speichern' }).click();
	const row = page.getByRole('listitem').filter({ hasText: `Docker ${id}` });
	await expect(row.getByText(/4 Objekte, zuletzt gelesen/)).toBeVisible();

	// Von der Navigation aus: einen anpassen, einen ignorieren, einen unverändert übernehmen.
	await page.getByRole('navigation').getByRole('link', { name: /Gefunden/ }).click();
	const find = (name: string) => page.getByRole('main').getByRole('listitem').filter({ hasText: name });
	await page.getByRole('searchbox', { name: 'Nach Name, IP oder MAC filtern' }).fill(id);
	await expect(find(web)).toBeVisible();
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await page.getByRole('button', { name: `Ignorieren: ${db}` }).click();
	await expect(find(db)).toHaveCount(0);
	await page.getByRole('button', { name: `Übernehmen: ${web}` }).click();
	await dialog.getByLabel('Titel').fill(`Webserver ${id}`);
	await dialog.getByRole('button', { name: 'Übernehmen' }).click();
	await expect(dialog).toHaveCount(0);
	await page.getByRole('checkbox', { name: `${old} auswählen` }).check();
	await page.getByRole('button', { name: '1 übernehmen' }).click();
	await dialog.getByRole('button', { name: 'Übernehmen' }).click();
	await expect(find(old)).toHaveCount(0);

	// Ports von Hand geändert: Racklore meldet die Abweichung und übernimmt erst auf Wunsch.
	type Node = { id: string; title: string };
	const nodes = ((await (await request.get('/api/v1/tree')).json()) as { nodes: Node[] }).nodes;
	const entry = nodes.find((n) => n.title === `Webserver ${id}`)!;
	const e = await (await request.get(`/api/v1/entries/${entry.id}`)).json();
	expect(e.ports).toHaveLength(1);
	const saved = await request.put(`/api/v1/entries/${entry.id}`, {
		data: { revision: e.revision, title: e.title, body: '', status: 'active', tags: [], fields: e.fields, interfaces: [], ports: [{ ...e.ports[0], hostPort: 9000 }] }
	});
	expect(saved.ok()).toBe(true);
	containers = [container(web, ports(8082)), container(db)];
	await page.goto('/admin/sources');
	await row.getByRole('button', { name: 'Jetzt scannen' }).click();
	await expect(row.getByText(/3 Objekte, zuletzt gelesen/)).toBeVisible();
	await page.goto(`/e/${entry.id}`);
	await expect(page.getByText('Gefunden: 8082:80/tcp')).toBeVisible();
	await page.getByRole('button', { name: 'Ports: gefundenen Wert übernehmen' }).click();
	await expect(page.getByText('Gefunden: 8082:80/tcp')).toHaveCount(0);
	expect((await (await request.get(`/api/v1/entries/${entry.id}`)).json()).ports[0].hostPort).toBe(8082);
	await page.goto('/found');
	await expect(page.getByRole('listitem').filter({ hasText: old }).getByText(/nicht gesehen/)).toBeVisible();

	// Quelle löschen: Die Einträge bleiben.
	await page.goto('/admin/sources');
	await row.getByRole('button', { name: 'Löschen' }).click();
	await dialog.getByRole('button', { name: 'Löschen' }).click();
	await expect(row).toHaveCount(0);
	expect((await request.get(`/api/v1/entries/${entry.id}`)).ok()).toBe(true);
});
