import { describe, expect, it } from 'vitest';
import { bytes, dayName, decimal, duration, level, rate, minutesOf, timeOf } from './format.ts';

describe('decimal', () => {
	it('keeps three digits, so numbers keep one width', () => {
		expect(decimal(3.14159)).toBe('3.14');
		expect(decimal(42.66)).toBe('42.7');
		expect(decimal(394.4)).toBe('394');
	});
});

describe('bytes', () => {
	it('steps by 1024 and moves up before four digits', () => {
		expect(bytes(50.4)).toBe('50 B');
		expect(bytes(0)).toBe('0 B');
		expect(bytes(1536)).toBe('1.50 KB');
		expect(bytes(999 * 1024)).toBe('999 KB');
		expect(bytes(1000 * 1024)).toBe('0.98 MB');
		expect(bytes(32 * 1024 ** 3)).toBe('32.0 GB');
	});

	it('reads a rate per second', () => {
		expect(rate(2 * 1024 ** 2)).toBe('2.00 MB/s');
	});
});

describe('duration', () => {
	it('picks minutes, hours, then days', () => {
		expect(duration(60)).toBe('1 minute');
		expect(duration(7200)).toBe('2 hours');
		expect(duration(23 * 3600 + 3599)).toBe('23 hours');
		expect(duration(86400)).toBe('1 day');
		expect(duration(5 * 86400)).toBe('5 days');
	});
});

describe('level', () => {
	it('turns warn at 65 and critical at 90', () => {
		expect(level(64.9)).toBe('good');
		expect(level(65)).toBe('warn');
		expect(level(90)).toBe('crit');
	});
});

describe('dayName', () => {
	const now = new Date(2026, 11, 13, 10).getTime();
	const at = (day: number) => new Date(2026, 11, day, 9).getTime();

	it('names today and yesterday in the language, with a capital', () => {
		expect(dayName(at(13), now, 'en-US')).toBe('Today');
		expect(dayName(at(12), now, 'en-US')).toBe('Yesterday');
		expect(dayName(at(13), now, 'it-IT')).toBe('Oggi');
		expect(dayName(at(12), now, 'it-IT')).toBe('Ieri');
	});

	it('names older days by their date, with a capital', () => {
		expect(dayName(at(11), now, 'en-US')).toBe('Fri, Dec 11');
		expect(dayName(at(11), now, 'it-IT')).toBe('Ven 11 dic');
	});
});

describe('minutesOf and timeOf', () => {
	it('read a time as it is typed, and write it on 24 hours', () => {
		const said = (t: string) => {
			const n = minutesOf(t);
			return n === undefined ? undefined : timeOf(n);
		};
		expect(['04:30', '4:30', '0430', '430', '4', '23:59', '00:00'].map(said)).toEqual([
			'04:30',
			'04:30',
			'04:30',
			'04:30',
			'04:00',
			'23:59',
			'00:00'
		]);
		expect(['', '24:00', '04:60', '4:3', ':30', '04:30:00'].map(said)).toEqual(
			Array(6).fill(undefined)
		);
	});
});
