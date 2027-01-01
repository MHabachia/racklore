import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

test('Hosts zeigen ihre Gäste, Ausfälle zuerst', async ({ page }) => {
	await page.goto('/');
	const racks = page.getByRole('region', { name: 'Was wo läuft' });
	await expect(racks.getByRole('link', { name: /^pve-0/ }).first()).toContainText('pve-0');
	await expect(racks.getByRole('link', { name: /win-test/ })).toContainText('Offline');
	await expect(racks.getByRole('link', { name: /paperless/ })).toContainText('Wartung');
});

test('Symbole für Tab und Startbildschirm sind erreichbar', async ({ page, request }) => {
	await page.goto('/');
	for (const [path, type] of [['/favicon.ico', 'image/x-icon'], ['/favicon.svg', 'image/svg+xml'], ['/apple-touch-icon.png', 'image/png'], ['/manifest.webmanifest', 'application/manifest+json']] as const) {
		const res = await request.get(path);
		expect(res.headers()['content-type'], path).toBe(type);
	}
	const { icons } = (await (await request.get('/manifest.webmanifest')).json()) as { icons: { src: string }[] };
	for (const { src } of icons) expect((await request.get(src)).headers()['content-type'], src).toBe('image/png');
});

test('Das Tab-Symbol zeigt Ausfälle', async ({ page }) => {
	const icon = page.locator('link[rel=icon][type]');
	await page.goto('/');
	await expect(page.getByRole('tree')).toBeVisible();
	await expect(icon).toHaveAttribute('href', /\/favicon\.svg$/);
	await page.route('**/api/v1/checks', (r) => r.fulfill({ json: { checks: [{ entryId: 'x', enabled: true, state: 'down', title: 'x', typeId: 'vm', slug: 'x', kind: 'tcp', error: '', latencyMs: 0, config: {} }] } }));
	await page.reload();
	await expect(icon).toHaveAttribute('href', /\/favicon-alert\.svg$/);
});

for (const theme of ['dark', 'light'] as const) {
	for (const path of ['/', '/views?as=table', '/views?as=table&type=vm&status=active', '/views?as=cards', '/checks', '/types', '/admin/webhooks', '/admin/backups', 'pve-01']) {
		test(`Barrierefreiheit ${theme} ${path}`, async ({ page, request }) => {
			let url = path;
			if (!path.startsWith('/')) {
				const { nodes } = (await (await request.get('/api/v1/tree')).json()) as { nodes: { id: string; title: string }[] };
				url = `/e/${nodes.find((n) => n.title === path)!.id}/x`;
			}
			await page.addInitScript((t) => localStorage.setItem('racklore-theme', t), theme);
			await page.goto(url);
			await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
			await page.waitForLoadState('networkidle');
			const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
			expect(violations.map((v) => `${v.id}: ${v.nodes.slice(0, 4).map((n) => `${n.target} ${n.any[0]?.message ?? ''}`).join(' | ')}`)).toEqual([]);
		});
	}
}
