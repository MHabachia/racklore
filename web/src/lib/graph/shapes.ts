import type { Station } from '#lib/api/client.ts';

/** Gestalt eines Geräts im Netzplan, in der Reihenfolge der Legende. */
export const looks = ['internet', 'router', 'firewall', 'switch', 'ap', 'host', 'nas', 'end'] as const;
export type Look = (typeof looks)[number];

const byDevice: Record<string, Look> = {
	internet: 'internet', router: 'router', modem: 'router', firewall: 'firewall', switch: 'switch', access_point: 'ap', server: 'host', mini_pc: 'host', nas: 'nas'
};

/** carries: Auf dem Gerät laufen VMs oder Container. */
export function lookOf(s: Pick<Station, 'deviceType' | 'role' | 'typeId'>, carries: boolean): Look {
	return byDevice[s.deviceType] ?? (s.role || (carries || s.typeId === 'host' ? 'host' : 'end'));
}

/** Maße ohne Gäste. */
export const SIZE: Record<Look, { width: number; height: number }> = {
	internet: { width: 150, height: 62 },
	router: { width: 204, height: 62 },
	firewall: { width: 204, height: 62 },
	switch: { width: 276, height: 78 },
	ap: { width: 208, height: 62 },
	host: { width: 212, height: 62 },
	nas: { width: 212, height: 70 },
	end: { width: 96, height: 80 }
};
/** So breit wird ein Switch höchstens, damit seine Ports nebeneinander passen. */
export const SWITCH_MAX = 640;
/** Zeile je Gast und die Zeile zum Auf- und Zuklappen. */
export const ROWS = { guest: 24, fold: 30 };
/** Rundes Symbol eines Endgeräts: Mitte und Radius. */
export const DISC = { x: 48, y: 22, r: 22 };
/** Höhe der Portleiste am unteren Rand eines Switches. */
export const STRIP = 15;

/** Breite einer beschrifteten Buchse. */
export const jackWidth = (text: string) => Math.max(20, text.length * 6.4 + 9);
