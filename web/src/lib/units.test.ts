import { describe, expect, it } from 'vitest';
import type { Unit } from './api.ts';
import { displayName, unitState } from './units.ts';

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
