import type { APIRequestContext } from '@playwright/test';

/** Nur für die Wegwerf-Instanz der Tests. */
export const admin = { username: 'admin', password: 'nur-fuer-browser-tests' };

type Entry = {
	folder: string; type: string; title: string; status?: string; ip?: string; ports?: number[]; tags?: string[];
	fields?: Record<string, string>; body?: string; on?: string;
};

const page = `Haupt-Hypervisor im Keller. Trägt alle produktiven VMs und Container.

> [!WARNING]
> Vor einem Neustart zuerst [[docker-01]] sauber herunterfahren, sonst verliert die Datenbank Schreibvorgänge.

## Speicher

| Pool | Laufwerke | Verwendung |
| --- | --- | --- |
| \`rpool\` | 2 × 1 TB NVMe, Spiegel | System, VM-Platten |
| \`tank\` | 2 × 4 TB SSD, Spiegel | Container, Vorlagen |

## Wartung

- [x] BIOS auf aktuellem Stand
- [x] Sicherung nach [[nas-01]] eingerichtet
- [ ] USV-Abschaltung testen

\`\`\`bash
zpool status -x
pveversion --verbose | head -n 3
\`\`\`
`;

/** Beispiel-Homelab, zugleich Grundlage der Bilder in der README. */
export const homelab: Entry[] = [
	{ folder: 'Hardware', type: 'rack', title: 'Rack Keller', fields: { units: '12', location: 'Keller' } },
	{ folder: 'Hardware', type: 'host', title: 'pve-01', status: 'active', ip: '10.0.10.11', ports: [8006], tags: ['produktiv', 'proxmox'], fields: { os: 'Proxmox VE 9', cpu: 'Ryzen 9 5950X', ram: '128 GB', url: 'https://10.0.10.11:8006' }, body: page },
	{ folder: 'Hardware', type: 'host', title: 'pve-02', status: 'active', ip: '10.0.10.12', ports: [8006], tags: ['proxmox'] },
	{ folder: 'Hardware', type: 'host', title: 'nas-01', status: 'active', ip: '10.0.10.20', ports: [445, 2049], tags: ['storage'], fields: { device_type: 'nas' } },
	{ folder: 'Hardware', type: 'device', title: 'opnsense', status: 'active', ip: '10.0.10.1', tags: ['netzwerk'], fields: { device_type: 'firewall' } },
	{ folder: 'Hardware', type: 'device', title: 'sw-core', status: 'active', ip: '10.0.10.2', tags: ['netzwerk'], fields: { device_type: 'switch' } },
	{ folder: 'Hardware', type: 'device', title: 'Glasfaser', status: 'active', fields: { device_type: 'internet' } },
	{ folder: 'Hardware', type: 'device', title: 'ap-flur', status: 'active', ip: '10.0.10.3', tags: ['netzwerk'], fields: { device_type: 'access_point' } },
	{ folder: 'Hardware', type: 'device', title: 'tv-wohnzimmer', status: 'active', ip: '10.0.30.21', fields: { device_type: 'tv' } },
	{ folder: 'Netzwerk', type: 'network', title: 'VLAN 10 Verwaltung', status: 'active', fields: { vlan_id: '10', cidr: '10.0.10.0/24', gateway: '10.0.10.1' } },
	{ folder: 'Netzwerk', type: 'network', title: 'VLAN 20 Server', status: 'active', fields: { vlan_id: '20', cidr: '10.0.20.0/24', gateway: '10.0.20.1' } },
	{ folder: 'Netzwerk', type: 'network', title: 'VLAN 30 IoT', status: 'active', fields: { vlan_id: '30', cidr: '10.0.30.0/24', gateway: '10.0.30.1' } },
	{ folder: 'Netzwerk', type: 'domain', title: 'lab.example.org', status: 'active' },
	{ folder: 'Virtualisierung', type: 'vm', title: 'docker-01', status: 'active', ip: '10.0.20.10', tags: ['docker', 'produktiv'], on: 'pve-01' },
	{ folder: 'Virtualisierung', type: 'vm', title: 'homeassistant', status: 'active', ip: '10.0.20.15', ports: [8123], tags: ['smarthome'], on: 'pve-01' },
	{ folder: 'Virtualisierung', type: 'lxc', title: 'adguard', status: 'active', ip: '10.0.20.53', ports: [53, 3000], tags: ['dns', 'produktiv'], on: 'pve-01' },
	{ folder: 'Virtualisierung', type: 'vm', title: 'win-test', status: 'offline', ip: '10.0.20.40', on: 'pve-02' },
	{ folder: 'Virtualisierung', type: 'lxc', title: 'pbs-01', status: 'active', ip: '10.0.20.30', ports: [8007], tags: ['backup'], on: 'pve-02' },
	{ folder: 'Dienste', type: 'container', title: 'paperless', status: 'maintenance', ports: [8000], tags: ['dokumente'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'authentik', status: 'active', ports: [9000], tags: ['produktiv', 'sso'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'portainer', status: 'active', ports: [9000], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'grafana', status: 'active', ports: [3001], tags: ['monitoring'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'immich', status: 'active', ports: [2283], tags: ['medien'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'jellyfin', status: 'active', ports: [8096], tags: ['medien'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'vaultwarden', status: 'active', ports: [8081], tags: ['produktiv'], on: 'docker-01' },
	{ folder: 'Dienste', type: 'container', title: 'uptime', status: 'planned', on: 'docker-01' },
	{ folder: 'Dokumentation', type: 'runbook', title: 'Stromausfall', tags: ['notfall'], body: 'Reihenfolge beim Einschalten: zuerst Netzwerk, dann [[nas-01]], dann [[pve-01]].' },
	{ folder: 'Dokumentation', type: 'guide', title: 'Neuen Dienst anlegen' },
	{ folder: 'Dokumentation', type: 'incident', title: '2026-11-03 Speicher voll' }
];

interface Wire { a: string; port: string; b: string; peer: string; untagged?: number; tagged?: number[]; medium?: string; speed?: number; label?: string }
export const wires: Wire[] = [
	{ a: 'Glasfaser', port: '', b: 'opnsense', peer: 'igb0', medium: 'fiber', speed: 1000 },
	{ a: 'opnsense', port: 'igb1', b: 'sw-core', peer: '1', untagged: 10, tagged: [20, 30], medium: 'copper', speed: 1000, label: 'blau' },
	{ a: 'sw-core', port: '3', b: 'pve-01', peer: 'eno1', untagged: 10, tagged: [20], medium: 'dac', speed: 10_000 },
	{ a: 'sw-core', port: '5', b: 'nas-01', peer: 'eth0', untagged: 10, medium: 'dac', speed: 10_000 },
	{ a: 'sw-core', port: '8', b: 'ap-flur', peer: 'lan', untagged: 10, tagged: [30], medium: 'copper', speed: 2500, label: 'grau' },
	{ a: 'ap-flur', port: '', b: 'tv-wohnzimmer', peer: '', untagged: 30, medium: 'wifi' }
];

async function ok<T>(res: Awaited<ReturnType<APIRequestContext['post']>>): Promise<T> {
	if (!res.ok()) throw new Error(`${res.url()}: ${res.status()} ${await res.text()}`);
	return (res.status() === 204 ? undefined : await res.json()) as T;
}

export async function fill(api: APIRequestContext) {
	const folders = new Map<string, string>();
	const ids = new Map<string, string>();
	for (const e of homelab) {
		if (!folders.has(e.folder)) folders.set(e.folder, (await ok<{ id: string }>(await api.post('/api/v1/folders', { data: { parentId: '', title: e.folder } }))).id);
		const { id } = await ok<{ id: string }>(await api.post('/api/v1/entries', {
			data: {
				parentId: folders.get(e.folder), typeId: e.type, title: e.title, status: e.status ?? '', body: e.body ?? '', tags: e.tags ?? [], fields: e.fields ?? {},
				interfaces: e.ip ? [{ name: 'eth0', mac: '', addresses: [e.ip] }] : [],
				ports: (e.ports ?? []).map((p) => ({ bindIp: '', hostPort: p, targetPort: p, proto: 'tcp' }))
			}
		}));
		ids.set(e.title, id);
	}
	const relate = async (source: string, targetName: string, type: string) =>
		ok(await api.post('/api/v1/relations', { data: { sourceId: ids.get(source), targetId: ids.get(targetName), type } }));
	for (const e of homelab) if (e.on) await relate(e.title, e.on, 'runs_on');
	await relate('pve-01', 'pbs-01', 'backs_up_to');
	await relate('pve-01', 'sw-core', 'connected_to');
	await relate('pve-01', 'Stromausfall', 'documented_in');
	await relate('immich', 'nas-01', 'depends_on');
	await relate('pve-02', 'sw-core', 'connected_to');
	for (const w of wires)
		await ok(await api.post('/api/v1/cables', { data: { a: { entryId: ids.get(w.a), port: w.port }, b: { entryId: ids.get(w.b), port: w.peer }, untagged: w.untagged ?? 0, tagged: w.tagged ?? [], medium: w.medium ?? '', speed: w.speed ?? 0, label: w.label ?? '', note: '' } }));
	await ok(await api.put(`/api/v1/networks/${ids.get('VLAN 10 Verwaltung')}/reservations/10.0.10.50`, { data: { purpose: 'Drucker, sobald er da ist' } }));
	let unit = 1;
	for (const title of ['nas-01', 'pve-02', 'pve-01', 'sw-core', 'opnsense']) {
		const height = title.startsWith('pve') || title === 'nas-01' ? 2 : 1;
		await ok(await api.put(`/api/v1/entries/${ids.get(title)}/placement`, { data: { rackId: ids.get('Rack Keller'), unit, height, face: 'front' } }));
		unit += height;
	}
}
