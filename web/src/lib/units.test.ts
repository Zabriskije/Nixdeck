import { describe, expect, it } from 'vitest';
import type { Unit } from './api.ts';
import {
	detailPath,
	displayName,
	groupName,
	stateName,
	tally,
	unitAt,
	unitState
} from './units.ts';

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

describe('stateName', () => {
	it("says systemd's states in plain words", () => {
		expect(stateName({ active: 'inactive' })).toBe('Stopped');
		expect(stateName({ active: 'deactivating' })).toBe('Stopping');
		expect(stateName({ active: 'maintenance' })).toBe('Maintenance');
	});
});

describe('detailPath and unitAt', () => {
	const caddy = { name: 'docker-caddy.service' };
	const twin = { name: 'podman-caddy.service' };
	const plex = { name: 'docker-plex-server.service' };

	it('names the page after the container', () => {
		expect(detailPath(plex, [caddy, plex])).toBe('/containers/plex-server');
		expect(unitAt('plex-server', [caddy, plex])).toBe(plex);
	});

	it("uses the service's name when two containers share one", () => {
		expect(detailPath(twin, [caddy, twin])).toBe('/containers/podman-caddy.service');
		expect(unitAt('podman-caddy.service', [caddy, twin])).toBe(twin);
	});
});

describe('tally', () => {
	const of = (...active: string[]) => active.map((a) => ({ active: a }));

	it('says each state there is, running first and Disabled last', () => {
		expect(tally(of('active', 'failed', 'active', 'inactive'), 1)).toBe(
			'2 running, 1 failed, 1 stopped, 1 disabled'
		);
		expect(tally(of('failed'), 0)).toBe('1 failed');
	});

	it('says all are running when they are', () => {
		expect(tally(of('active', 'active'), 0)).toBe('All running');
	});
});

describe('groupName', () => {
	it.each([
		['docker-compose-paperless-root', 'paperless'],
		['podman-compose-media-root.target', 'media'],
		['homepage', 'homepage'],
		['homepage.target', 'homepage']
	])('%s is %s', (target, name) => {
		expect(groupName(target)).toBe(name);
	});
});
