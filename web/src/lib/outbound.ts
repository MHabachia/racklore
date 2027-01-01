import { formatIPv4, parseIPv4 } from './network.ts';

const EXAMPLE = '192.168.1.0/24';
const LOCAL = [['10.0.0.0', 8], ['172.16.0.0', 12], ['192.168.0.0', 16], ['100.64.0.0', 10]] as const;
const inside = (ip: number, net: number, bits: number) => Math.floor(ip / 2 ** (32 - bits)) === Math.floor(net / 2 ** (32 - bits));

/** Rechnername oder IP aus einer URL, "host:port" oder einem bloßen Host. */
function hostOf(address: string): string {
	try {
		return new URL(address.includes('://') ? address : `x://${address}`).hostname;
	} catch {
		return '';
	}
}

/** Das /24 um eine private IPv4-Adresse. Wie groß das Netz wirklich ist, weiß nur der Betreiber. */
function guess(address: string): string | undefined {
	const ip = parseIPv4(hostOf(address));
	if (ip === null || !LOCAL.some(([net, bits]) => inside(ip, parseIPv4(net)!, bits))) return;
	return `${formatIPv4(ip - (ip % 256))}/24`;
}

/** Zeile für racklore.env, die zu den bisher freigegebenen Netzen die der Adressen ergänzt. */
export function allowLine(current: readonly string[], addresses: readonly string[]): { line: string; example: boolean } {
	const nets = addresses.map(guess).filter((n) => n !== undefined);
	const example = !nets.length || nets.every((n) => current.includes(n));
	return { line: `RACKLORE_OUTBOUND_ALLOW=${[...new Set([...current, ...(example ? [EXAMPLE] : nets)])].join(',')}`, example };
}
