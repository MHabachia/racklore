import assert from 'node:assert/strict';
import { test } from 'node:test';
import { days, formatDuration, formatShare, latencyPaths } from './history.ts';

const now = new Date(2026, 11, 31, 15, 30);
const hour = (day: number, h: number, extra = {}) => ({ at: new Date(2026, 11, day, h).toISOString(), checks: 10, failed: 0, latencyMs: 20, maxMs: 40, upS: 3600, downS: 0, ...extra });

test('Tage folgen der eigenen Zeitzone, ohne Messung bleiben sie leer', () => {
	const list = days([hour(29, 23, { upS: 1800, downS: 1800, failed: 5 }), hour(30, 0), hour(30, 1, { latencyMs: 50, failed: 0 })], 4, now);
	assert.deepEqual(list.map((d) => d.start.getDate()), [28, 29, 30, 31]);
	assert.deepEqual(list.map((d) => d.uptime), [null, 0.5, 1, null]);
	assert.deepEqual(list.map((d) => d.latency), [null, 20, 35, null]);
});

test('Ein Ausfall erscheint nie als 100 %', () => {
	const plain = (s: string) => s.replace(/\u00a0/g, ' ');
	assert.equal(plain(formatShare(1, 'de')), '100 %');
	assert.equal(plain(formatShare(0.99999, 'de')), '99,99 %');
	assert.equal(plain(formatShare(0.57, 'de')), '57 %');
	assert.equal(plain(formatShare(0, 'de')), '0 %');
});

test('Dauer in höchstens zwei Einheiten', () => {
	const plain = (ms: number) => formatDuration(ms, 'en').replace(/\u00a0/g, ' ');
	assert.equal(plain(20_000), '1 min');
	assert.equal(plain(90 * 60_000), '1 hr 30 min');
	assert.equal(plain(120 * 60_000), '2 hr');
	assert.equal(plain(49 * 3_600_000), '2 days 1 hr');
});

test('Die Antwortzeit bricht bei fehlenden Stunden ab', () => {
	const from = new Date(2026, 11, 30, 0).getTime();
	const { paths, max } = latencyPaths([hour(29, 1), hour(30, 0), hour(30, 1, { latencyMs: 40 }), hour(30, 2, { failed: 10 }), hour(30, 5)], from, from + 10 * 3_600_000, 100, 10);
	assert.equal(max, 40);
	assert.deepEqual(paths, ['M0.0 5.0h0.1L10.0 0.0', 'M50.0 5.0h0.1']);
});
