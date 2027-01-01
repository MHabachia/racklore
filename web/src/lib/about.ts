const REPO = 'https://github.com/MHabachia/racklore';

/** Selbst gebaute Stände heißen „dev“ oder anders. Zu ihnen gibt es bei GitHub weder Änderungen noch ein eigenes Handbuch. */
export const released = (version: string) => /^v\d+\.\d+\.\d+(-[\dA-Za-z.-]+)?$/.test(version);

export const releasePage = (version: string) => (released(version) ? `${REPO}/releases/tag/${version}` : `${REPO}/releases`);

export const links = (version: string) => ({
	repo: REPO,
	changes: releasePage(version),
	handbook: `${REPO}/blob/${released(version) ? version : 'main'}/docs/handbuch.md`,
	issues: `${REPO}/issues`,
	license: `${REPO}/blob/${released(version) ? version : 'main'}/LICENSE`
});

/** Vorangestelltes „v“ gehört zum Tag, nicht zur Version. */
export const plain = (version: string) => (released(version) ? version.slice(1) : version);

export const updateSteps = [
	'docker compose exec -T racklore /usr/local/bin/racklore backup --out - > racklore-backup.tar.gz',
	'docker compose pull',
	'docker compose up -d'
];
