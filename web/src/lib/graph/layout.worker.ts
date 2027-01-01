import { layout } from './layout.ts';

export interface LayoutJob { count: number; edges: Int32Array; start?: Float64Array; pinned?: boolean }

self.onmessage = (event: MessageEvent<LayoutJob>) => {
	const { count, edges, start, pinned } = event.data;
	self.postMessage(layout(count, edges, start, pinned));
};
