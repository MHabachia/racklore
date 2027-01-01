const table = Uint32Array.from({ length: 256 }, (_, n) => {
	for (let k = 0; k < 8; k++) n = n & 1 ? 0xedb88320 ^ (n >>> 1) : n >>> 1;
	return n;
});

export function crc32(data: Uint8Array, crc = 0): number {
	crc = ~crc;
	for (const byte of data) crc = table[(crc ^ byte) & 255]! ^ (crc >>> 8);
	return ~crc >>> 0;
}

/**
 * Packt ausgewählte Ordner unkomprimiert, damit der Server nur ein Format lesen muss.
 * Das einfache ZIP-Format endet bei 65.535 Dateien und 4 GB, beides liegt weit über den Uploadgrenzen.
 */
export async function zip(files: { path: string; data: Blob }[]): Promise<Blob> {
	const parts: BlobPart[] = [];
	const directory: BlobPart[] = [];
	let offset = 0;
	let directorySize = 0;
	for (const { path, data } of files) {
		const name = new TextEncoder().encode(path);
		let crc = 0;
		const reader = data.stream().getReader();
		for (let r = await reader.read(); !r.done; r = await reader.read()) crc = crc32(r.value, crc);

		const common = new DataView(new ArrayBuffer(26));
		common.setUint16(0, 20, true); // nötige Version
		common.setUint16(2, 0x800, true); // Namen in UTF-8
		common.setUint16(8, 0x21, true); // 1.1.1980, ohne Aussage
		common.setUint32(10, crc, true);
		common.setUint32(14, data.size, true);
		common.setUint32(18, data.size, true);
		common.setUint16(22, name.length, true);
		parts.push(new Uint8Array([0x50, 0x4b, 3, 4]), common.buffer, name, data);

		const tail = new DataView(new ArrayBuffer(14));
		tail.setUint32(10, offset, true);
		directory.push(new Uint8Array([0x50, 0x4b, 1, 2, 20, 0]), common.buffer, tail.buffer, name);
		offset += 30 + name.length + data.size;
		directorySize += 46 + name.length;
	}
	const end = new DataView(new ArrayBuffer(22));
	end.setUint32(0, 0x06054b50, true);
	end.setUint16(8, files.length, true);
	end.setUint16(10, files.length, true);
	end.setUint32(12, directorySize, true);
	end.setUint32(16, offset, true);
	return new Blob([...parts, ...directory, end.buffer], { type: 'application/zip' });
}
