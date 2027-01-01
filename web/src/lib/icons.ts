/** Ein Symbol auf 20er-Raster: fill ist getönte Fläche mit Kontur, line nur Kontur, dots sind Punkte. */
export interface Glyph {
	fill?: string;
	line?: string;
	dots?: [number, number][];
}
/** Gruppe bestimmt die Farbe. Der Name steht immer daneben, Farbe allein trägt keine Bedeutung. */
export type IconGroup = 'compute' | 'net' | 'store' | 'doc';

const box = (x: number, y: number, w: number, h: number, r = 1.2) =>
	`M${x + r} ${y}h${w - 2 * r}a${r} ${r} 0 0 1 ${r} ${r}v${h - 2 * r}a${r} ${r} 0 0 1-${r} ${r}h-${w - 2 * r}a${r} ${r} 0 0 1-${r}-${r}v-${h - 2 * r}a${r} ${r} 0 0 1 ${r}-${r}z`;
const circle = (x: number, y: number, r: number) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0-${2 * r} 0z`;

/** Symbole der Eintragstypen. Die Schlüssel stehen in der Datenbank und dürfen nicht umbenannt werden. */
const groups: Record<IconGroup, Record<string, Glyph>> = {
	compute: {
		host: { fill: box(2.5, 3.5, 15, 5.5), line: `${box(2.5, 11, 15, 5.5)}M10 6.250h4.5M10 13.750h4.5`, dots: [[5.5, 6.25], [5.5, 13.75]] },
		vm: { fill: box(2.5, 3, 15, 10.5, 1.5), line: 'M7 17h6M6 6.500l2.200 1.800L6 10.100M10.500 10.300H14' },
		lxc: { fill: 'M10 2.500l6.500 3.700L10 10 3.500 6.200z', line: 'M3.500 6.200v7.500l6.500 3.800 6.500-3.800V6.200M10 10v7.500' },
		container: { fill: box(2, 5, 16, 10.5), line: 'M6 8v4.500M10 8v4.500M14 8v4.500' },
		service: { fill: box(2.5, 3.5, 15, 13, 1.8), line: 'M2.500 7.500h15M6 12.500h2l1.300-2 1.700 3.500 1.200-1.500H14' },
		laptop: { fill: box(4, 4, 12, 9), line: 'M2 16h16' },
		cloud: { fill: 'M6 15.500a3.700 3.700 0 0 1-.500-7.300 4.800 4.800 0 0 1 9.200-.700 4 4 0 0 1-.200 8z' },
		server: { fill: box(5, 2.5, 10, 15), line: 'M7.500 6h5M7.500 9h5', dots: [[10, 14]] },
		minipc: { fill: box(2.5, 7, 15, 7, 1.8), line: 'M9 10.500h5.500M5 16h10', dots: [[5.7, 10.5]] },
		desktop: { fill: box(2, 4, 10.5, 8), line: `${box(14.5, 4, 3.5, 12, 1)}M7.250 12v4M4.500 16h5.500` },
		phone: { fill: box(6, 2, 8, 16, 1.8), line: 'M9 15.300h2' },
		tablet: { fill: box(3.5, 2.5, 13, 15, 1.6), line: 'M8.500 14.800h3' },
		tv: { fill: box(2, 5.5, 16, 10), line: 'M7 2.500l3 3 3-3M6.500 18h7' },
		gamepad: { fill: 'M6.500 5.500h7a4.500 4.500 0 0 1 4.400 5.500l-.700 3a2 2 0 0 1-3.500.800L12.200 13H7.800l-1.500 1.800a2 2 0 0 1-3.500-.800l-.700-3a4.500 4.500 0 0 1 4.400-5.500z', line: 'M7 7.800v3M5.500 9.300h3', dots: [[12.3, 10.3], [14.3, 8.3]] },
		web: { fill: box(2.5, 3.5, 15, 13), line: 'M2.500 7.500h15M9 10l1.500 4.500 1.200-1.800 1.800-1.200z' },
		play: { fill: box(2.5, 3.5, 15, 13, 2), line: 'M8.300 7.200v5.600l4.700-2.800z' },
		mail: { fill: box(2.5, 4.5, 15, 11), line: 'M3 5.500l7 5.500 7-5.500' },
		gauge: { fill: 'M2.500 14.500a7.500 7.500 0 0 1 15 0z', line: 'M10 14.500l3-4.500' },
		bolt: { fill: 'M11.500 2.500l-7 9H9.500l-1 6 7-9h-5z' },
		code: { fill: box(2.5, 3.5, 15, 13), line: 'M7.500 7.500 5 10l2.500 2.500M12.500 7.500 15 10l-2.500 2.500M10.800 7l-1.600 6' }
	},
	net: {
		network: { fill: box(7, 2.5, 6, 4.5, 1), line: `${box(2, 13, 5.5, 4.5, 1)}${box(12.5, 13, 5.5, 4.5, 1)}M10 7v3M4.750 13v-3h10.500v3` },
		device: { fill: box(2, 10.5, 16, 6), line: 'M14.500 10.500V3.500M11 10.500V6', dots: [[5.3, 13.5], [8.5, 13.5]] },
		domain: { fill: circle(10, 10, 7.5), line: 'M2.500 10h15M10 2.500c-4.500 4.500-4.500 10.500 0 15M10 2.500c4.500 4.500 4.500 10.500 0 15' },
		camera: { fill: box(2, 6, 11.5, 8.5), line: 'M13.500 9l4.500-2.500v7.500l-4.500-2.500' },
		printer: { fill: box(2.5, 7.5, 15, 6.5), line: 'M5.500 7.500V3h9v4.500M5.500 11.500h9V17h-9z' },
		sensor: { fill: circle(10, 14, 3.3), line: 'M8 11.300V4.500a2 2 0 0 1 4 0v6.800M14.500 5H17M14.500 8H17' },
		firewall: { fill: box(2.5, 3.5, 15, 13), line: 'M2.500 7.800h15M2.500 12.200h15M10 3.500v4.300M6 7.800v4.400M14 7.800v4.400M10 12.200v4.300' },
		wifi: { line: 'M2.500 8c4.300-4 10.700-4 15 0M5.200 11c2.800-2.500 6.800-2.500 9.600 0', dots: [[10, 14.5]] },
		key: { fill: circle(6.5, 13.5, 3.7), line: 'M9.200 10.800 16.500 3.500M13.500 6.500l2.700 2.700' },
		router: { fill: box(2, 10, 16, 6.5), line: 'M5.500 10 4 3.500M14.500 10 16 3.500M8 6.800c1.200-1.100 2.800-1.100 4 0', dots: [[5.3, 13.3], [8.5, 13.3], [14.7, 13.3]] },
		modem: { fill: box(5.5, 2.5, 9, 15), line: 'M8 14.500h4', dots: [[10, 5.8], [10, 8.6], [10, 11.4]] },
		switch: { fill: box(1.5, 5.5, 17, 9), line: 'M4 11.500V8.500h2.500v3M8.750 11.500V8.500h2.500v3M13.500 11.500V8.500H16v3' },
		accesspoint: { fill: 'M3 16.500c0-5 14-5 14 0z', line: 'M7 9.500c1.800-1.500 4.200-1.500 6 0M4 6.300c3.500-3.100 8.500-3.100 12 0' },
		smarthome: { fill: 'M3 9l7-6 7 6v8H3z', line: 'M7.300 11.700c1.600-1.400 3.800-1.400 5.400 0', dots: [[10, 14.2]] },
		chip: { fill: box(5.5, 5.5, 9, 9), line: 'M8 5.500v-3M12 5.500v-3M8 17.500v-3M12 17.500v-3M5.500 8h-3M5.500 12h-3M17.500 8h-3M17.500 12h-3' },
		dns: { fill: 'M4 3.500h9l3 2.500-3 2.500H4z', line: 'M10 8.500V11M10 16v2M16 11H7l-3 2.500L7 16h9z' },
		proxy: { fill: circle(8, 10, 3), line: 'M1.500 10H5M10.500 8.300 17.500 4M11 10h7M10.500 11.700l7 4.300' }
	},
	store: {
		storage: { fill: 'M3.500 5c0-3.300 13-3.300 13 0s-13 3.300-13 0z', line: 'M3.500 5v10c0 3.300 13 3.300 13 0V5M3.500 10c0 3.300 13 3.300 13 0' },
		rack: { fill: 'M6 5h8v3H6z', line: `${box(3.5, 2, 13, 16)}M6 11h8M6 14.500h8` },
		database: { fill: box(3, 3.5, 14, 13), line: 'M3 8h14M3 12.200h14M8 8v8.500' },
		battery: { fill: box(2, 6, 14, 8.5), line: 'M18 9v2.500M9.700 7.800 7.500 10.500h3l-2.200 2.700' },
		nas: { fill: box(2.5, 3.5, 15, 13), line: `${box(5, 6, 2.6, 8, 0.5)}${box(8.7, 6, 2.6, 8, 0.5)}${box(12.4, 6, 2.6, 8, 0.5)}` },
		backup: { fill: circle(11, 10, 6.5), line: 'M11 6.500V10l2.500 1.500M2 8l2.500 2.500L7 8' }
	},
	doc: {
		note: { fill: 'M4 3h12v9.500L11.500 17H4z', line: 'M11.500 17v-4.500H16M7 6.500h6M7 9.500h4' },
		guide: { fill: 'M4 2.500h12v15H4z', line: 'M7 6h6M7 9.300h6M7 12.600h3.500' },
		runbook: { fill: box(3.5, 3, 13, 14.5, 1.5), line: 'M6.300 7.500l1.100 1.100 2-2.200M6.300 12.500l1.100 1.100 2-2.200M12 7.500h2M12 12.500h2' },
		incident: { fill: 'M10 3l7.500 13.500h-15z', line: 'M10 8v4', dots: [[10, 14.2]] }
	}
};

export const typeIcons: Record<string, Glyph> = Object.assign({}, ...Object.values(groups));
const groupOf = new Map(Object.entries(groups).flatMap(([g, set]) => Object.keys(set).map((name) => [name, g as IconGroup])));
export const iconGroup = (name: string): IconGroup => groupOf.get(name) ?? 'doc';

/** Symbol je Geräteart. Die Schlüssel sind die Werte des Feldes device_type. */
export const deviceIcons: Record<string, string> = {
	router: 'router', firewall: 'firewall', modem: 'modem', switch: 'switch', access_point: 'accesspoint', server: 'server', nas: 'nas', mini_pc: 'minipc',
	ups: 'battery', desktop: 'desktop', laptop: 'laptop', phone: 'phone', tablet: 'tablet', printer: 'printer', camera: 'camera', smart_home: 'smarthome',
	iot: 'chip', tv: 'tv', console: 'gamepad', internet: 'domain'
};

/** Das eigene Symbol geht vor, dann zählt die Geräteart, dann der Typ. Unbekannte Namen, etwa aus einer neueren Version, gelten als nicht gesetzt. */
export const pickIcon = (own = '', deviceType = '', ofType = 'note') =>
	Object.hasOwn(typeIcons, own) ? own : (deviceIcons[deviceType] ?? ofType);

/** Bedienung mit getönter Fläche, passend zu den Typsymbolen. */
export const placeIcons: Record<string, Glyph> = {
	home: { fill: 'M3 9l7-6 7 6v8h-4.700v-5H7.700v5H3z' },
	sheet: { fill: box(2.5, 3, 15, 4.5, 1), line: 'M2.500 7.500V16a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1V7.500M2.500 12h15M8 7.500V17' },
	map: { fill: circle(5, 5, 2.5), line: `${circle(15, 7.5, 2.5)}${circle(8.5, 15.5, 2.5)}M7.400 5.600l5.200 1.300M5.900 7.400l1.800 5.700M13.500 9.600l-3.600 4` },
	radar: { line: 'M10 2.500a7.500 7.500 0 1 0 7.500 7.500M10 6.200a3.800 3.800 0 1 0 3.800 3.800M10 10l5.500-5.500', dots: [[10, 10]] },
	pulse: { line: 'M2 10.500h3.500L8 4l4 12 2.500-5.500H18' },
	folder: { fill: 'M2 4.500h5.500l2 2.500H18v9.500H2z' },
	file: { fill: 'M5 2h6.500L16 6.500V18H5z', line: 'M11.500 2v4.500H16' }
};

/** Kleine Strichsymbole der Bedienung auf 16er-Raster. */
export const uiIcons: Record<string, string> = {
	pointer: 'M3.500 2.500l9 5-4 1.200L6.500 13z',
	hand: 'M5 8.500V4.300a1 1 0 0 1 2 0V7.500V3a1 1 0 0 1 2 0v4.500V3.800a1 1 0 0 1 2 0V9c0 3.200-1.200 5-3.600 5-2 0-3-1.200-4.700-4.200.400-1.100 1.400-.900 2.300 0',
	pen: 'M3 13l.700-3L10.500 3.200l2.300 2.300L6 12.300z',
	user: 'M8 2.500a2.700 2.700 0 1 0 0 5.400 2.700 2.700 0 0 0 0-5.400M2.800 13.500c.6-5 9.800-5 10.400 0',
	logout: 'M6.500 2.500h-4v11h4M6 8h8M11 5l3 3-3 3',
	'folder-plus': 'M14.500 8V5.500h-7l-1.500-2H1.500V13H8M12.500 9.800v4.700M10.200 12.100h4.700',
	chevron: 'M6 4l4 4-4 4',
	plus: 'M8 3v10M3 8h10',
	copy: 'M5.500 5.500h8v8h-8zM10.500 5.500v-3h-8v8h3',
	filter: 'M2 4h12M4.500 8h7M7 12h2',
	trash: 'M2.500 4.500h11M6 4.500v-2h4v2M4 4.500l.700 9h6.600l.700-9',
	close: 'M4 4l8 8M12 4l-8 8',
	menu: 'M2 4h12M2 8h12M2 12h12',
	panel: 'M2 3h12v10H2zM10 3v10',
	sun: 'M8 5a3 3 0 1 0 0 6 3 3 0 0 0 0-6M8 1v1.500M8 13.500V15M1 8h1.500M13.500 8H15M3 3l1 1M12 12l1 1M3 13l1-1M12 4l1-1',
	moon: 'M13 9.500A5.500 5.500 0 0 1 6.500 3 5.500 5.500 0 1 0 13 9.500z',
	image: 'M2 3h12v10H2zM2 11l3.500-3.500 3 3 2-2L14 12M10.500 5.800h.1',
	media: 'M2 3h12v10H2zM6.500 5.500v5l4-2.500z',
	archive: 'M2 2.500h12v3.500H2zM3 6v7.500h10V6M6.500 8.500h3',
	upload: 'M8 11V3M4.500 6.500 8 3l3.500 3.500M2.500 13.500h11',
	download: 'M8 3v8M4.500 7.500 8 11l3.500-3.500M2.500 13.500h11',
	undo: 'M6 3L3 6l3 3M3 6h6.500a3.500 3.500 0 0 1 0 7H6',
	redo: 'M10 3l3 3-3 3M13 6H6.500a3.500 3.500 0 0 0 0 7H10',
	cable: 'M3 2.500v3a2 2 0 0 0 2 2h6a2 2 0 0 1 2 2v4M1.500 2.500h3M11.500 13.500h3',
	path: 'M3.500 3v6.500a3 3 0 0 0 3 3H13M10.500 10l2.500 2.500-2.500 2.500',
	power: 'M8 1.500v6M4.500 4a5.200 5.200 0 1 0 7 0',
	swap: 'M3 5.500h10L10 2.500M13 10.500H3l3 3',
	minus: 'M3 8h10',
	up: 'M4 10l4-4 4 4',
	down: 'M4 6l4 4 4-4',
	star: 'M8 1.8l1.900 4 4.300.500-3.200 3 .900 4.300L8 11.500l-3.900 2.100.900-4.300-3.200-3 4.300-.500z',
	eye: 'M1.500 8C4 3.500 12 3.500 14.500 8 12 12.500 4 12.500 1.500 8M8 6a2 2 0 1 0 0 4 2 2 0 0 0 0-4',
	search: 'M7 2.500a4.500 4.500 0 1 0 0 9 4.500 4.500 0 0 0 0-9M10.300 10.300 14 14',
	check: 'M3 8.500 6.500 12 13 4.500',
	bell: 'M3 11.500h10c-1.500-1.500-1-3-1.300-5C11.300 1.800 4.700 1.800 4.300 6.500 4 8.500 4.500 10 3 11.500M6.500 13.500h3',
	more: 'M3.500 7.500a.5.5 0 1 0 0 1 .5.5 0 0 0 0-1M8 7.500a.5.5 0 1 0 0 1 .5.5 0 0 0 0-1M12.500 7.500a.5.5 0 1 0 0 1 .5.5 0 0 0 0-1'
};
