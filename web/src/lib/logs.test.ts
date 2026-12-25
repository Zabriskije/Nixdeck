import { describe, expect, it } from 'vitest';
import { append, level, plain, segments } from './logs.ts';

describe('level', () => {
	it.each([
		['{"level":"error","msg":"x"}', 'error'],
		['{"level":"info","msg":"x","error":"none"}', undefined],
		['level=warn msg="slow"', 'warn'],
		['time=1 lvl=info msg="error count 0"', undefined],
		['ERROR [app] could not connect', 'error'],
		['2026-12-13 WARN cache full', 'warn'],
		['[error] something', 'error'],
		['Error: boom', 'error'],
		['GET /errors 200', undefined],
		["docker-x.service: Failed with result 'exit-code'.", 'error'],
		['\x1b[31mERROR\x1b[0m bad', 'error'],
		['plain line', undefined]
	])('%s', (line, want) => {
		expect(level(line)).toBe(want);
	});
});

describe('append', () => {
	it('drops the oldest only while the newest are in view', () => {
		expect(append([1, 2, 3], [4], 3, true)).toEqual([2, 3, 4]);
		expect(append([1, 2, 3], [4], 3, false)).toEqual([1, 2, 3, 4]);
	});
});

describe('segments', () => {
	it('splits the line where its colors change', () => {
		expect(segments('\x1b[32mINFO\x1b[0m  \x1b[1;36m200\x1b[22m ok')).toEqual([
			{ text: 'INFO', color: 'var(--color-ansi-green)' },
			{ text: '  ' },
			{ text: '200', color: 'var(--color-ansi-cyan)', bold: true },
			{ text: ' ok', color: 'var(--color-ansi-cyan)', bold: false, dim: false }
		]);
	});

	it('skips the colors it does not draw, and other escapes', () => {
		expect(segments('\x1b[38;5;196mx\x1b[2Ky')).toEqual([{ text: 'x' }, { text: 'y' }]);
		expect(plain('\x1b[38;2;1;2;3mx\x1b[0m')).toBe('x');
	});
});
