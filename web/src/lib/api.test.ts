import { describe, expect, it } from 'vitest';
import { sumUsage } from './api.ts';

describe('sumUsage', () => {
	it('adds the running ones; a disk or net one has not got is unknown', () => {
		const a = { cpu: 1, memory: 10, disk: { in: 1, out: 2 }, net: { in: 3, out: 4 } };
		const b = { cpu: 2, memory: 20, disk: { in: 1, out: 1 } };
		expect(sumUsage([a, undefined, { ...b, net: { in: 1, out: 1 } }])).toEqual({
			cpu: 3,
			memory: 30,
			disk: { in: 2, out: 3 },
			net: { in: 4, out: 5 }
		});
		expect(sumUsage([a, b])?.net).toBeUndefined();
		expect(sumUsage([undefined, undefined])).toBeUndefined();
	});
});
