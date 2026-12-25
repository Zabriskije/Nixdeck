import type { Point } from './api.ts';

/** How far back the history goes, in milliseconds: as far as the server keeps it. */
export const historySpan = 60 * 60 * 1000;

/** The least time between two points, in milliseconds, but for the last: as the server keeps them. */
const pointEvery = 5000;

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

/**
 * history with the latest reading's point: always the last, in place of the one before it while
 * that is too close to its own to stay.
 */
export function advance(history: Point[], point: Point): Point[] {
	const [before, last] = history.slice(-2);
	const close = last && last.t - before.t < pointEvery;
	return extend(close ? history.slice(0, -1) : history, [point]);
}
