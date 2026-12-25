import { describe, expect, it } from 'vitest';
import type { Point } from './api.ts';
import { advance, extend, historySpan } from './history.ts';

const at = (t: number, cpu = 0) => ({ t, system: { cpu } }) as Point;

describe('extend', () => {
	it('adds what comes after', () => {
		expect(extend([at(1), at(2)], [at(3)]).map((p) => p.t)).toEqual([1, 2, 3]);
	});

	it('keeps a time once, the newer copy', () => {
		const got = extend([at(1), at(2, 5)], [at(2, 9), at(3)]);
		expect(got.map((p) => [p.t, p.system.cpu])).toEqual([
			[1, 0],
			[2, 9],
			[3, 0]
		]);
	});

	it('takes a whole history in place of the one it has', () => {
		expect(extend([at(5)], [at(1), at(5)]).map((p) => p.t)).toEqual([1, 5]);
	});

	it('drops what is older than the span', () => {
		expect(extend([at(1), at(2)], [at(historySpan + 2)]).map((p) => p.t)).toEqual([
			historySpan + 2
		]);
	});

	it('leaves the history as it is with nothing to add', () => {
		const h = [at(1)];
		expect(extend(h, [])).toBe(h);
	});
});

describe('advance', () => {
	it('keeps the points apart, the last the latest', () => {
		let h: Point[] = [];
		for (let s = 0; s <= 12; s++) h = advance(h, at(s * 1000));
		expect(h.map((p) => p.t / 1000)).toEqual([0, 5, 10, 12]);
	});

	it('keeps every point of a slow pace', () => {
		let h: Point[] = [];
		for (let m = 0; m < 3; m++) h = advance(h, at(m * 60_000));
		expect(h).toHaveLength(3);
	});
});
