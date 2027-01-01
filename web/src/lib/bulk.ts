/** Führt eine Aktion je Eintrag aus und sammelt Fehler, statt beim ersten abzubrechen. */
export async function runEach<T>(items: readonly T[], action: (item: T) => Promise<unknown>, onprogress: (done: number) => void = () => {}, parallel = 4): Promise<{ item: T; error: unknown }[]> {
	const failed: { index: number; item: T; error: unknown }[] = [];
	let next = 0;
	let done = 0;
	async function worker() {
		while (next < items.length) {
			const index = next++;
			const item = items[index]!;
			try {
				await action(item);
			} catch (error) {
				failed.push({ index, item, error });
			}
			onprogress(++done);
		}
	}
	await Promise.all(Array.from({ length: Math.min(parallel, items.length) }, worker));
	return failed.sort((a, b) => a.index - b.index).map(({ item, error }) => ({ item, error }));
}
