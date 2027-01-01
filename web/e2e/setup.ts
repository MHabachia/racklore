import { request, type FullConfig } from '@playwright/test';
import { admin, fill } from './seed.ts';

/** Richtet beim ersten Lauf die leere Instanz ein und meldet sich danach nur noch an. */
export default async function (config: FullConfig) {
	const { baseURL, storageState } = config.projects[0]!.use;
	const api = await request.newContext({ baseURL });
	const { needed } = (await (await api.get('/api/v1/setup')).json()) as { needed: boolean };
	if (needed) {
		const token = process.env.RACKLORE_SETUP_TOKEN;
		if (!token) throw new Error('RACKLORE_SETUP_TOKEN fehlt. Das Token steht im Log der Testinstanz.');
		const res = await api.post('/api/v1/setup', { data: { token, displayName: 'Admin', ...admin } });
		if (!res.ok()) throw new Error(`Einrichtung: ${res.status()}`);
		const steps = (await (await api.get('/api/v1/getting-started')).json()) as { shown: boolean };
		if (!steps.shown) throw new Error('Nach der Einrichtung fehlen die ersten Schritte.');
		await fill(api);
		// Die Karte gilt für alle. Ihre eigenen Tests bringen den Stand selbst mit, die übrigen sehen die gewohnte Übersicht.
		await api.put('/api/v1/getting-started', { data: { shown: false } });
	} else {
		const res = await api.post('/api/v1/auth/login', { data: admin });
		if (!res.ok()) throw new Error('Das ist keine Testinstanz: Die Anmeldung mit dem Testkonto schlug fehl.');
	}
	await api.storageState({ path: storageState as string });
	await api.dispose();
}
