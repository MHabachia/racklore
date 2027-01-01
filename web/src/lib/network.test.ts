import assert from 'node:assert/strict';
import { test } from 'node:test';
import { formatIPv4, nextFree, parseIPv4, parseRange, subnet } from './network.ts';

const ip = (s: string) => parseIPv4(s)!;

test('Subnetze', () => {
	assert.deepEqual(subnet('10.0.10.0/24'), { first: ip('10.0.10.1'), last: ip('10.0.10.254'), total: 254 });
	assert.deepEqual(subnet('192.168.1.0/31')?.total, 2);
	assert.equal(subnet('192.168.1.7/32')?.total, 1);
	assert.equal(subnet('255.0.0.0/8')?.total, 2 ** 24 - 2);
	for (const bad of ['', 'fd00::/64', '10.0.0.0', '10.0.0.0/33', '10.0.0/8', '10.0.0.256/24']) assert.equal(subnet(bad), null, bad);
	assert.equal(formatIPv4(ip('255.254.1.0')), '255.254.1.0');
});

test('DHCP-Bereiche', () => {
	const want = { from: ip('10.0.10.100'), to: ip('10.0.10.199') };
	for (const s of ['10.0.10.100-10.0.10.199', '10.0.10.100 – 10.0.10.199', '10.0.10.100 bis 10.0.10.199', '10.0.10.100-199']) assert.deepEqual(parseRange(s), want, s);
	for (const bad of ['', 'ja', '10.0.10.9', '10.0.10.9-10.0.10.1', '10.0.0.1-2-3']) assert.equal(parseRange(bad), null, bad);
});

test('nächste freie Adresse', () => {
	const net = subnet('10.0.0.0/29')!;
	const used = (...s: string[]) => new Set(s.map(ip));
	assert.equal(nextFree(net, used('10.0.0.1'), null), ip('10.0.0.2'));
	assert.equal(nextFree(net, used('10.0.0.1'), parseRange('10.0.0.2-5')), ip('10.0.0.6'));
	assert.equal(nextFree(net, used('10.0.0.1', '10.0.0.6'), parseRange('10.0.0.2-10.0.0.200')), null);
});
