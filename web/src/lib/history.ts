import type { Point } from './api.ts';

/** How far back the history goes, in milliseconds: as far as the server keeps it. */
export const historySpan = 60 * 60 * 1000;

/**
 * history with points added: oldest first, each time once (the newer copy wins), none older than
 * historySpan before the last.
 */
export function extend(history: Point[], points: Point[]): Point[] {
	if (points.length === 0) return history;
	const first = points[0].t;
	const kept = history.filter((p) => p.t < first);
	const all = [...kept, ...points];
	const since = all[all.length - 1].t - historySpan;
	return all.filter((p) => p.t > since);
}
