import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allowLine } from './outbound.ts';

const line = (current: string[], ...addresses: string[]) => {
	const r = allowLine(current, addresses);
	return `${r.line.replace('RACKLORE_OUTBOUND_ALLOW=', '')}${r.example ? ' (Beispiel)' : ''}`;
};

test('Netz aus URL, Host mit Port und bloßer Adresse', () => {
	assert.equal(line([], 'https://10.0.10.11:8006'), '10.0.10.0/24');
	assert.equal(line([], '192.168.178.20:22'), '192.168.178.0/24');
	assert.equal(line([], '172.31.255.254'), '172.31.255.0/24');
	assert.equal(line([], '100.64.3.7'), '100.64.3.0/24');
});

test('Vorhandene Freigaben bleiben stehen, nichts doppelt', () => {
	assert.equal(line(['172.31.250.2/32'], 'https://10.0.10.11', 'https://10.0.10.12', 'https://10.0.20.1'), '172.31.250.2/32,10.0.10.0/24,10.0.20.0/24');
});

test('Ohne private IPv4-Adresse steht dort ein Beispiel', () => {
	for (const a of ['', 'localhost', '127.0.0.1', 'nas.lan', 'https://wiki.example.org', '8.8.8.8', '172.32.0.1', '169.254.169.254', '[fd00::1]:80', 'kein host']) assert.equal(line([], a), '192.168.1.0/24 (Beispiel)', a);
	assert.equal(line(['10.0.10.0/24'], '10.0.10.5'), '10.0.10.0/24,192.168.1.0/24 (Beispiel)');
	assert.equal(line(['192.168.1.0/24'], 'nas.lan'), '192.168.1.0/24 (Beispiel)');
});
