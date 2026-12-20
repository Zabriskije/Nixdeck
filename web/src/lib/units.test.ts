import { describe, expect, it } from 'vitest';
import type { Unit } from './api.ts';
import {
	detailPath,
	displayName,
	groupActive,
	groupName,
	groupPath,
	ownDescription,
	reached,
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

	it("tells a running container's health, and only a running one's", () => {
		expect(unitState(unit('active'), { status: 'healthy' })).toBe('good');
		expect(unitState(unit('active'), { status: 'starting' })).toBe('warn');
		expect(unitState(unit('active'), { status: 'unhealthy' })).toBe('crit');
		expect(unitState(unit('deactivating'), { status: 'unhealthy' })).toBe('warn');
	});
});

describe('displayName', () => {
	it('keeps only the container', () => {
		expect(displayName(unit('active'))).toBe('plex-server');
	});
});

describe('ownDescription', () => {
	it("says one written by hand, not NixOS's or none", () => {
		const name = 'docker-plex-server.service';
		expect(ownDescription({ name, description: 'Media server' })).toBe('Media server');
		expect(ownDescription({ name, description: 'Container plex-server' })).toBeUndefined();
		expect(ownDescription({ name, description: '' })).toBeUndefined();
	});
});

describe('stateName', () => {
	it("says systemd's states in plain words", () => {
		expect(stateName({ active: 'inactive' })).toBe('Stopped');
		expect(stateName({ active: 'deactivating' })).toBe('Stopping');
		expect(stateName({ active: 'maintenance' })).toBe('Maintenance');
	});

	it('adds the health of a running container when it is not healthy', () => {
		expect(stateName({ active: 'active' }, { status: 'healthy' })).toBe('Running');
		expect(stateName({ active: 'active' }, { status: 'starting' })).toBe(
			'Running, not healthy yet'
		);
		expect(stateName({ active: 'active' }, { status: 'unhealthy' })).toBe('Running, unhealthy');
		expect(stateName({ active: 'failed' }, { status: 'unhealthy' })).toBe('Failed');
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
	const of = (...active: string[]) => active.map((a, i) => ({ name: `u${i}`, active: a }));

	it('says each state there is, running first and Disabled last', () => {
		expect(tally(of('active', 'failed', 'active', 'inactive'), 1)).toBe(
			'2 running, 1 failed, 1 stopped, 1 disabled'
		);
		expect(tally(of('failed'), 0)).toBe('1 failed');
	});

	it('says all are running when they are', () => {
		expect(tally(of('active', 'active'), 0)).toBe('All running');
		expect(tally(of('active', 'active'), 0, { u0: { status: 'healthy' } })).toBe('All running');
	});

	it('tells the running containers not healthy among them', () => {
		const health = { u1: { status: 'unhealthy' }, u2: { status: 'starting' } } as const;
		expect(tally(of('active', 'active', 'active', 'failed'), 1, health)).toBe(
			'3 running (1 unhealthy, 1 starting), 1 failed, 1 disabled'
		);
		expect(tally(of('active', 'active'), 0, { u0: { status: 'unhealthy' } })).toBe(
			'All running (1 unhealthy)'
		);
		// Only a running one's health counts.
		expect(tally(of('failed'), 0, { u0: { status: 'unhealthy' } })).toBe('1 failed');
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

describe('reached', () => {
	// web needs db and redis; db needs disk; app, from elsewhere, needs web.
	const units = (active: (n: string) => string) =>
		[
			{ name: 'd-app', needs: ['d-web'] },
			{ name: 'd-disk' },
			{ name: 'd-db', needs: ['d-disk'] },
			{ name: 'd-redis' },
			{ name: 'd-web', needs: ['d-db', 'd-redis'] }
		].map((u) => ({ ...u, active: active(u.name) }));
	const all = units(() => 'active');
	const none = units(() => 'inactive');

	it('stops and restarts what needs it, through what needs that, when running', () => {
		expect(reached(['d-disk'], 'stop', all)).toEqual(['d-app', 'd-db', 'd-web']);
		expect(reached(['d-redis'], 'restart', all)).toEqual(['d-app', 'd-web']);
		expect(
			reached(
				['d-disk'],
				'stop',
				units((n) => (n === 'd-app' ? 'failed' : 'active'))
			)
		).toEqual(['d-db', 'd-web']);
		expect(reached(['d-app'], 'stop', all)).toEqual([]);
	});

	it('starts what it needs that is not running', () => {
		expect(reached(['d-web'], 'start', none)).toEqual(['d-disk', 'd-db', 'd-redis']);
		expect(
			reached(
				['d-web'],
				'start',
				units((n) => (n === 'd-db' ? 'active' : 'inactive'))
			)
		).toEqual(['d-disk', 'd-redis']);
	});

	it('from a group, only what is outside it', () => {
		expect(reached(['d-disk', 'd-db', 'd-redis', 'd-web'], 'stop', all)).toEqual(['d-app']);
	});
});

describe('groupActive', () => {
	it('runs when all its containers do', () => {
		expect(groupActive([unit('active'), unit('active')])).toBe('active');
		expect(groupActive([unit('active'), unit('inactive')])).toBe('inactive');
		expect(groupActive([unit('active'), unit('failed')])).toBe('failed');
		expect(groupActive([unit('activating'), unit('failed')])).toBe('activating');
		expect(groupActive([])).toBe('inactive');
	});
});

describe('groupPath', () => {
	it('is under the group’s name, or its target’s when a container has the same', () => {
		const target = 'docker-compose-paperless-root.target';
		expect(groupPath(target, [{ name: 'docker-paperless-web.service' }])).toBe(
			'/containers/paperless'
		);
		expect(groupPath(target, [{ name: 'docker-paperless.service' }])).toBe(
			`/containers/${encodeURIComponent(target)}`
		);
	});
});
