// Fotografiert eine leere Wegwerf-Instanz für README und Handbuch. Aufruf über pictures.sh, siehe README.md.
import { chromium, expect, request, type Locator, type Page } from '@playwright/test';
import { admin, fill } from '../e2e/seed.ts';

const { RACKLORE_URL: baseURL, RACKLORE_SETUP_TOKEN: token } = process.env;
if (!baseURL || !token) throw new Error('RACKLORE_URL und RACKLORE_SETUP_TOKEN fehlen, siehe pictures.sh.');
const target = '../docs/bilder';
const HOUR = 3_600_000;

const api = await request.newContext({ baseURL });
async function send(method: 'post' | 'put', path: string, data?: object) {
	const res = await api[method](`/api/v1${path}`, { data });
	if (!res.ok()) throw new Error(`${path}: ${res.status()} ${await res.text()}`);
}
await send('post', '/setup', { token, displayName: 'Admin', ...admin });

const browser = await chromium.launch();
const context = await browser.newContext({ baseURL, storageState: await api.storageState(), locale: 'de-DE', colorScheme: 'dark', viewport: { width: 1280, height: 810 }, reducedMotion: 'reduce' });

/** Der Browser geht zwei Stunden vor. So steht überall „vor 2 Stunden“, egal wie lange der Lauf dauert. */
const clock = Date.now() + 2 * HOUR + 60_000;
const now = Math.floor(clock / HOUR) * HOUR;
const ago = (hours: number) => new Date(now - hours * HOUR).toISOString();
await context.clock.setFixedTime(clock);
await context.addInitScript(() => localStorage.removeItem('racklore-expanded')); // jedes Bild beginnt mit zugeklapptem Baum
await context.addInitScript(() => localStorage.setItem('racklore-plan-hint', 'seen'));

async function shoot(name: string, path: string, prepare: (page: Page) => Promise<unknown> | Locator) {
	const page = await context.newPage();
	await page.goto(path);
	const shown = prepare(page);
	await (shown instanceof Promise ? shown : expect(shown).toBeVisible());
	await page.waitForLoadState('networkidle');
	await page.evaluate(() => document.fonts.ready);
	await page.screenshot({ path: `${target}/${name}.jpg`, type: 'jpeg', quality: 82, animations: 'disabled', caret: 'hide' });
	await page.close();
	console.log(name);
}

// Die ersten Schritte zeigt nur eine leere Instanz.
await shoot('erste-schritte', '/', (p) => p.getByRole('region', { name: 'Erste Schritte' }).getByText('racklore.env'));
await send('put', '/getting-started', { shown: false });
await fill(api);

const { nodes } = (await (await api.get('/api/v1/tree')).json()) as { nodes: { id: string; title: string; slug: string; typeId: string; parentId: string }[] };
const node = (title: string) => {
	const n = nodes.find((x) => x.title === title);
	if (!n) throw new Error(`Eintrag fehlt: ${title}`);
	return n;
};
const entry = (title: string) => `/e/${node(title).id}/${node(title).slug}`;

// Was Wochen dauert oder fremde Geräte braucht, liefert das Skript selbst: Messwerte und Funde.
const watched = [
	{ title: 'win-test', state: 'down', since: ago(1), latencyMs: 0, error: 'refused', uptime: 0.9713, kind: 'ping', target: '10.0.20.40' },
	{ title: 'homeassistant', state: 'up', since: ago(900), latencyMs: 12, error: '', uptime: 1, kind: 'http', target: 'https://10.0.20.15:8123', cert: 10 },
	{ title: 'nas-01', state: 'up', since: ago(900), latencyMs: 1, error: '', uptime: 0.99986, kind: 'tcp', target: '10.0.10.20:445' },
	{ title: 'pve-01', state: 'up', since: ago(71), latencyMs: 8, error: '', uptime: 0.9958, kind: 'http', target: 'https://10.0.10.11:8006', cert: 212 }
];
await context.route('**/api/v1/checks', (r) => r.fulfill({ json: { checks: watched.map(({ title, kind, target: to, cert, ...c }) => ({
	...c, kind, title, entryId: node(title).id, slug: node(title).slug, typeId: node(title).typeId, enabled: true, checkedAt: ago(0),
	...(cert ? { certExpires: ago(-24 * cert), certWarning: cert <= 14 } : {}), config: { kind, target: to, interval: 300, insecure: false, enabled: true }
})) } }));
await context.route('**/check/history', (r) => r.fulfill({ json: {
	hours: Array.from({ length: 90 * 24 }, (_, i) => {
		const hour = 90 * 24 - 1 - i;
		const down = (hour >= 72 && hour < 75) || (hour >= 1000 && hour < 1009) ? 3600 : 0;
		const latencyMs = down ? 0 : 8 + (hour % 24 > 18 ? 4 : hour % 5);
		return { at: ago(hour), checks: 12, failed: down ? 12 : 0, latencyMs, maxMs: latencyMs * 3, upS: 3600 - down, downS: down };
	}),
	uptime: { day: 1, week: 0.98214, month: 0.99583, quarter: 0.99444 },
	outages: [{ began: ago(74), ended: ago(71), reason: 'timeout' }, { began: ago(1008), ended: ago(999), reason: 'refused' }]
} }));

const find = (key: string, typeId: string, title: string, origins: string[], more: object = {}) =>
	({ key, title, typeId, deviceType: '', vendor: '', detail: '', macs: [], ips: [], on: '', online: true, ignored: false, firstSeen: ago(1), parentId: '', reason: '', origins: origins.map((name) => ({ sourceId: name, name, kind: name.toLowerCase(), online: true, lastSeen: ago(0) })), ...more });
const match = (title: string, reason: string) => ({ match: node(title), reason });
const proposals = [
	find('n30', 'network', 'IoT', ['UniFi'], { detail: '10.0.30.0/24', ...match('VLAN 30 IoT', 'vlan') }),
	find('n40', 'network', 'Gäste', ['UniFi'], { detail: '10.0.40.0/24' }),
	find('pve1', 'host', 'pve-01', ['Proxmox', 'UniFi'], { ips: ['10.0.10.11'], vendor: 'Supermicro', ...match('pve-01', 'ip') }),
	find('pve2', 'host', 'pve-02', ['Proxmox'], { ips: ['10.0.10.12'], ...match('pve-02', 'ip') }),
	find('ap', 'device', 'AP Flur', ['UniFi'], { deviceType: 'access_point', ips: ['10.0.10.3'], detail: 'U7 Pro', ...match('ap-flur', 'ip') }),
	find('printer', 'device', 'Brother-Drucker', ['UniFi'], { deviceType: 'printer', ips: ['10.0.30.44'], vendor: 'Brother' }),
	find('gitea', 'lxc', 'gitea', ['Proxmox'], { ips: ['10.0.20.61'], on: 'pve-02' }),
	find('traefik', 'container', 'traefik', ['Docker'], { detail: 'traefik:v3.6', on: 'docker-01' }),
	find('redis', 'container', 'paperless-redis', ['Docker'], { detail: 'redis:8', on: 'docker-01' })
];
const withFinds = async () => {
	await context.route('**/api/v1/discoveries', (r) => r.fulfill({ json: { proposals, deviations: [], missing: [], issues: [] } }));
	await context.route('**/api/v1/discoveries/summary', (r) => r.fulfill({ json: { sources: 3, failing: 0, open: proposals.length, issues: 0 } }));
};

await shoot('uebersicht', '/', (p) => p.getByRole('region', { name: 'Was wo läuft' }));
await shoot('eintrag', entry('pve-01'), (p) => p.getByRole('heading', { name: 'Wartung' }));
await shoot('verlauf', entry('homeassistant'), (p) => p.getByRole('img', { name: /^Verfügbarkeit je Tag/ }));
await shoot('pruefungen', '/checks', (p) => p.getByRole('heading', { name: 'Konflikte' }));
await shoot('rack', '/views?as=rack', (p) => p.getByRole('main').getByText('Rack Keller'));
await shoot('netze', '/views?as=network', (p) => p.getByText('Drucker, sobald er da ist'));
await shoot('karte', '/map', async (p) => {
	await expect(p.getByText(/Beziehungen$/).last()).toBeVisible();
	await p.waitForTimeout(3000); // bis die Anordnung zur Ruhe kommt
});
await shoot('netzplan', `/map/plan?entry=${node('nas-01').id}`, (p) => p.getByRole('heading', { name: 'Weg vom Internet' }));
await shoot('netzplan-menue', '/map/plan', async (p) => {
	await p.getByRole('button', { name: /^sw-core,/ }).click({ button: 'right' });
	await expect(p.getByRole('menu')).toBeVisible();
});
await shoot('netzplan-auswahl', '/map/plan', async (p) => {
	for (const name of ['pve-01', 'pve-02', 'nas-01']) await p.getByRole('button', { name: new RegExp(`^${name},`) }).click({ modifiers: ['Shift'] });
	await expect(p.getByRole('region', { name: '3 ausgewählt' })).toBeVisible();
});
await shoot('startreihenfolge', '/boot-order', (p) => p.getByRole('heading', { name: 'VMs und LXCs' }));
await shoot('kabel', entry('sw-core'), async (p) => {
	await p.getByRole('tab', { name: 'Beziehungen' }).click();
	await expect(p.getByRole('heading', { name: 'Weg vom Internet' })).toBeVisible();
});
await shoot('symbole', entry('opnsense'), async (p) => {
	await p.getByRole('button', { name: 'Symbol von „opnsense“ ändern' }).click();
	await expect(p.getByRole('dialog')).toBeVisible();
});
await shoot('handbuch', '/print/handbook', async (p) => {
	await p.getByRole('checkbox', { name: 'Startreihenfolge' }).uncheck();
	await expect(p.getByRole('heading', { name: 'Netzplan' })).toBeVisible();
});

for (let i = 0; i < 2; i++) {
	await send('post', '/backups');
	await expect.poll(async () => {
		const b = (await (await api.get('/api/v1/backups')).json()) as { running: boolean; backups: object[] };
		return !b.running && b.backups.length > i;
	}).toBe(true);
	await new Promise((next) => setTimeout(next, 1100)); // der Dateiname nennt die Sekunde
}
await shoot('backups', '/admin/backups', (p) => p.getByRole('row').nth(2));
const urgent = ['check.down', 'check.up', 'check.certificate', 'backup.failed'];
await send('post', '/webhooks', { name: 'Gotify im Keller', url: 'https://gotify.example.org', events: urgent, active: true, kind: 'gotify', lang: 'de', token: 'beispiel' });
await send('post', '/webhooks', { name: 'Handy', url: 'https://ntfy.example.org/racklore', events: urgent, active: true, kind: 'ntfy', lang: 'de' });
await shoot('meldungen', '/admin/webhooks', async (p) => {
	await p.getByRole('listitem').filter({ hasText: 'Gotify im Keller' }).getByRole('button', { name: 'Bearbeiten' }).click();
	await expect(p.getByRole('dialog')).toBeVisible();
});

const pick = async (page: Page, titles: string[]) => {
	for (const t of titles) await page.getByRole('row').filter({ hasText: t }).getByRole('checkbox').check();
};
await shoot('rueckgaengig', '/views?as=table', async (p) => {
	await pick(p, ['grafana', 'immich']);
	await p.getByRole('button', { name: 'In den Papierkorb' }).click();
	const confirm = p.getByRole('dialog').getByRole('button', { name: /Papierkorb|Löschen/ });
	if (await confirm.isVisible()) await confirm.click();
	await expect(p.getByRole('button', { name: 'Rückgängig', exact: true })).toBeVisible();
});
for (const title of ['grafana', 'immich']) await send('post', `/trash/nodes/${node(title).id}/restore`);

await context.route('**/api/v1/about', (r) => r.fulfill({ json: { version: 'v1.1.0', updates: { auto: true, error: '', checkedAt: ago(0), newer: { version: 'v1.2.0', publishedAt: ago(20) } } } }));
await shoot('info', '/about', (p) => p.getByText('docker compose pull', { exact: true }));
await context.unroute('**/api/v1/about');

await withFinds();
await shoot('gefunden', '/found', (p) => p.getByText('Brother-Drucker'));

await context.unroute('**/api/v1/discoveries');
await context.unroute('**/api/v1/discoveries/summary');
await context.addInitScript(() => localStorage.setItem('racklore-theme', 'light'));
await shoot('tabelle-hell', '/views?as=table', (p) => pick(p, ['grafana', 'immich', 'jellyfin']));

await browser.close();
await api.dispose();
