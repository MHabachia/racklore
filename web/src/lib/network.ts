export interface Subnet { first: number; last: number; total: number }

export function parseIPv4(s: string): number | null {
	const parts = s.trim().split('.');
	if (parts.length !== 4 || !parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) < 256)) return null;
	return parts.reduce((n, p) => n * 256 + Number(p), 0);
}

export const formatIPv4 = (n: number) => [24, 16, 8, 0].map((shift) => Math.floor(n / 2 ** shift) % 256).join('.');

/** Nutzbare Adressen eines IPv4-Subnetzes ohne Netz- und Broadcast-Adresse; null bei IPv6. */
export function subnet(cidr: string): Subnet | null {
	const [address = '', length = ''] = cidr.split('/');
	const base = parseIPv4(address);
	const bits = Number(length);
	if (base === null || !/^\d+$/.test(length) || bits > 32) return null;
	const size = 2 ** (32 - bits);
	const start = Math.floor(base / size) * size;
	const [first, last] = bits >= 31 ? [start, start + size - 1] : [start + 1, start + size - 2];
	return { first, last, total: last - first + 1 };
}

/** Liest "10.0.10.100-10.0.10.199", auch mit Gedankenstrich oder "bis"; alles andere ergibt null. */
export function parseRange(s: string): { from: number; to: number } | null {
	const [a, b, ...rest] = s.split(/\s*(?:-|–|\bbis\b|\bto\b)\s*/);
	const from = parseIPv4(a ?? '');
	let to = parseIPv4(b ?? '');
	if (to === null && from !== null && /^\d{1,3}$/.test(b ?? '') && Number(b) < 256) to = Math.floor(from / 256) * 256 + Number(b);
	return from === null || to === null || rest.length || to < from ? null : { from, to };
}

/** Erste Adresse, die weder vergeben, Gateway noch Teil des DHCP-Bereichs ist. */
export function nextFree(net: Subnet, used: ReadonlySet<number>, dhcp: { from: number; to: number } | null): number | null {
	for (let ip = net.first; ip <= net.last; ip++) {
		if (dhcp && ip >= dhcp.from && ip <= dhcp.to) ip = dhcp.to;
		else if (!used.has(ip)) return ip;
	}
	return null;
}
