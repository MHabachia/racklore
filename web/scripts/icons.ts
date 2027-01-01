// Erzeugt die Bilddateien aus static/favicon.svg. Nur nach einer Änderung am Logo nötig, siehe README.md.
import { chromium } from '@playwright/test';
import { readFileSync, writeFileSync } from 'node:fs';

const svg = readFileSync('static/favicon.svg', 'utf8');
const square = svg.replace(' rx="7"', '');
const maskable = square.replace('viewBox="0 0 32 32"', 'viewBox="-4 -4 40 40"').replace('<rect width="32" height="32"', '<rect x="-4" y="-4" width="40" height="40"');

const browser = await chromium.launch();
async function png(source: string, size: number) {
	const page = await browser.newPage({ viewport: { width: size, height: size } });
	await page.setContent(`<style>body{margin:0}svg{display:block;width:${size}px;height:${size}px}</style>${source}`);
	const image = await page.screenshot({ omitBackground: true });
	await page.close();
	return image;
}
writeFileSync('static/apple-touch-icon.png', await png(square, 180));
writeFileSync('static/icon-192.png', await png(svg, 192));
writeFileSync('static/icon-512.png', await png(svg, 512));
writeFileSync('static/icon-maskable-512.png', await png(maskable, 512));

// ICO: Kopf, ein Verzeichniseintrag je Größe, danach die PNG-Daten
const images: { size: number; data: Buffer }[] = [];
for (const size of [16, 32, 48]) images.push({ size, data: await png(svg, size) });
const head = Buffer.alloc(6 + 16 * images.length);
head.writeUInt16LE(1, 2);
head.writeUInt16LE(images.length, 4);
let offset = head.length;
images.forEach(({ size, data }, i) => {
	const at = 6 + 16 * i;
	head.writeUInt8(size, at);
	head.writeUInt8(size, at + 1);
	head.writeUInt16LE(1, at + 4);
	head.writeUInt16LE(32, at + 6);
	head.writeUInt32LE(data.length, at + 8);
	head.writeUInt32LE(offset, at + 12);
	offset += data.length;
});
writeFileSync('static/favicon.ico', Buffer.concat([head, ...images.map((i) => i.data)]));
await browser.close();
