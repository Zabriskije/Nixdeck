import { beforeEach, describe, expect, it } from 'vitest';
import { toasts, type Toast } from './toasts.svelte.ts';

const t = (key: string, text = key): Toast => ({ key, kind: 'error', text });
const keys = () => toasts.shown.map((s) => s.key);

beforeEach(() => {
	for (const s of toasts.shown) toasts.close(s.key);
	toasts.hold('a', []);
	toasts.hold('b', []);
});

describe('toasts', () => {
	it('shows three at most, a new one pushing out the oldest', () => {
		['1', '2', '3', '4'].forEach((k) => toasts.say(t(k)));
		expect(keys()).toEqual(['2', '3', '4']);
	});

	it('shows one problem once: the new toast takes its place', () => {
		toasts.say(t('1', 'old'));
		toasts.say(t('2'));
		toasts.say(t('1', 'new'));
		expect(toasts.shown.map((s) => s.text)).toEqual(['2', 'new']);
	});

	it("keeps a state's toast while it lasts, and drops it when it ends", () => {
		toasts.hold('a', [t('x', 'one')]);
		toasts.say(t('1'));
		toasts.hold('a', [t('x', 'two')]);
		expect(toasts.shown.map((s) => s.text)).toEqual(['two', '1']);
		toasts.hold('a', []);
		expect(keys()).toEqual(['1']);
	});

	it("brings a state's toast closed back only once it ends and starts again", () => {
		toasts.hold('a', [t('x')]);
		toasts.close('x');
		toasts.hold('a', [t('x')]);
		expect(keys()).toEqual([]);
		toasts.hold('a', []);
		toasts.hold('a', [t('x')]);
		expect(keys()).toEqual(['x']);
	});

	it("brings a state's toast closed back when reminded, if it lasts", () => {
		toasts.hold('a', [t('x'), t('y')]);
		toasts.close('x');
		toasts.remind('b');
		expect(keys()).toEqual(['y']);
		toasts.remind('a');
		expect(keys()).toEqual(['y', 'x']);
		toasts.close('x');
		toasts.hold('a', []);
		toasts.remind('a');
		expect(keys()).toEqual([]);
	});

	it("treats a state's toast pushed out as closed", () => {
		toasts.hold('a', [t('x')]);
		['1', '2', '3'].forEach((k) => toasts.say(t(k)));
		toasts.hold('a', [t('x')]);
		expect(keys()).toEqual(['1', '2', '3']);
	});

	it("leaves an action's error to its close", () => {
		toasts.say(t('1'));
		toasts.hold('b', [t('y')]);
		toasts.hold('b', []);
		expect(keys()).toEqual(['1']);
	});
});
