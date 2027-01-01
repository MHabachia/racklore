import type { Conflicts } from './api/client.ts';

const kinds = ['ips', 'ports', 'reserved', 'dhcp', 'sockets'] as const;
export const conflictCount = (c: Conflicts) => kinds.reduce((sum, k) => sum + c[k].length, 0);
/** Höchstens so viele je Art, für die Übersicht. */
export const fewer = (c: Conflicts, limit: number): Conflicts =>
	({ ...c, ips: c.ips.slice(0, limit), ports: c.ports.slice(0, limit), reserved: c.reserved.slice(0, limit), dhcp: c.dhcp.slice(0, limit), sockets: c.sockets.slice(0, limit) });
