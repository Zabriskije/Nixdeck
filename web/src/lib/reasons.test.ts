import { describe, expect, it } from 'vitest';
import type { EngineProblem } from './api.ts';
import { enginesNotice, engineProblem, healthNotices, neededBy, unmanaged } from './reasons.ts';

describe('unmanaged', () => {
	it('names the function hiding the containers', () => {
		expect(unmanaged({ reason: 'conditional', mk: 'mkMerge' })).toBe(
			"Uses `mkMerge`, so Sysdeck can't tell which containers it declares. Declare them without it."
		);
	});

	it('names the other file, or says it is outside the folder', () => {
		expect(unmanaged({ reason: 'shared', container: 'web', file: 'caddy.nix' })).toBe(
			'`web` is also declared in `caddy.nix`: rename one, or remove it from a file.'
		);
		expect(unmanaged({ reason: 'shared', container: 'web' })).toBe(
			'`web` is also declared outside the stacks folder: rename one, or remove it from a file.'
		);
	});

	it('tells how to fix a container needing one outside the file', () => {
		expect(
			unmanaged({ reason: 'dependsOutside', container: 'web', needs: 'db', file: 'db.nix' })
		).toBe('`web` needs `db`, in `db.nix`: put them in one file, as a group.');
		expect(unmanaged({ reason: 'dependsOutside', container: 'web', needs: 'db' })).toBe(
			'`web` needs `db`, declared outside the stacks folder: move `db` into this file.'
		);
	});
});

describe('neededBy', () => {
	it('names each container needing the file, with where it is', () => {
		expect(neededBy([{ name: 'app', file: 'app.nix' }, { name: 'jellyfin' }])).toBe(
			'Needed by `app` (`app.nix`), `jellyfin` (outside the stacks folder): disabling it would break the rebuild.'
		);
	});
});

describe('engineProblem', () => {
	it('says why an engine did not answer, and what to do', () => {
		const p = { engine: 'docker', socket: '/run/docker.sock', units: [] as string[] } as const;
		expect(engineProblem({ ...p, why: 'denied' })).toBe(
			"`Docker` denied access to Sysdeck (`/run/docker.sock`): add Sysdeck's user to the `docker` group."
		);
		expect(engineProblem({ ...p, why: 'stopped' })).toBe(
			"`Docker` is not running, so the containers' usage is missing."
		);
		expect(engineProblem({ ...p, why: 'failed', error: 'timeout' })).toBe(
			"`Docker` did not answer (`timeout`), so the containers' usage is missing."
		);
	});

	it("says whose Podman it is, when a user's own", () => {
		const p = {
			engine: 'podman',
			user: 'alice',
			socket: '/run/sysdeck-podman/alice.sock',
			units: ['podman-app.service']
		} as const;
		expect(engineProblem({ ...p, units: [...p.units], why: 'stopped' })).toBe(
			"`alice`'s `Podman` is not running, so the containers' usage is missing."
		);
		expect(engineProblem({ ...p, units: [...p.units], why: 'denied' })).toBe(
			"`alice`'s `Podman` denied access to Sysdeck (`/run/sysdeck-podman/alice.sock`): run `systemctl restart sysdeck-podman-alice.socket`."
		);
	});

	it('keeps to the engines of the containers named', () => {
		const problems = [
			{
				engine: 'docker',
				socket: '/run/docker.sock',
				why: 'stopped',
				units: ['docker-caddy.service']
			}
		] satisfies EngineProblem[];
		expect(enginesNotice([...problems])?.text).toContain('`Docker`');
		expect(enginesNotice([...problems], ['docker-caddy.service'])?.text).toContain('`Docker`');
		expect(enginesNotice([...problems], ['podman-web.service'])).toBeUndefined();
		expect(enginesNotice([])).toBeUndefined();
	});
});

describe('healthNotices', () => {
	const health = {
		'docker-web.service': { status: 'unhealthy', output: 'connection refused' },
		'docker-db.service': { status: 'unhealthy' },
		'docker-cache.service': { status: 'healthy' }
	} as const;

	it("says what a container's failing check printed", () => {
		expect(healthNotices(health, ['docker-web.service'])).toEqual([
			{ text: 'Unhealthy: connection refused', tone: 'warn' }
		]);
		expect(healthNotices(health, ['docker-cache.service'])).toEqual([]);
		expect(healthNotices(undefined, ['docker-web.service'])).toEqual([]);
	});

	it("names each of a group's unhealthy containers", () => {
		expect(
			healthNotices(health, ['docker-web.service', 'docker-db.service', 'docker-cache.service'])
		).toEqual([
			{ text: '`web` is unhealthy: connection refused', tone: 'warn' },
			{ text: '`db` is unhealthy: its last check printed nothing.', tone: 'warn' }
		]);
	});
});
