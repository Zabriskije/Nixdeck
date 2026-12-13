import { describe, expect, it } from 'vitest';
import type { Unit } from './api.ts';
import { displayName, unitColor, unitState } from './units.ts';

const unit = (active: string): Unit => ({
	name: 'docker-plex-server.service',
	description: '',
	load: 'loaded',
	active,
	sub: ''
});

describe('unitState', () => {
	it('maps the active state to a color', () => {
		expect(unitState(unit('active'))).toBe('good');
		expect(unitState(unit('failed'))).toBe('crit');
		expect(unitState(unit('activating'))).toBe('warn');
		expect(unitState(unit('inactive'))).toBe('idle');
	});
});

describe('displayName', () => {
	it('keeps only the container', () => {
		expect(displayName(unit('active'))).toBe('plex-server');
	});
});

describe('unitColor', () => {
	it('gives a name the same color whatever the order of the names', () => {
		expect(unitColor('b', ['a', 'b', 'c'])).toBe(unitColor('b', ['c', 'b', 'a']));
	});
	it('gives each name its own color', () => {
		const names = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'];
		expect(new Set(names.map((n) => unitColor(n, names))).size).toBe(names.length);
	});
});
