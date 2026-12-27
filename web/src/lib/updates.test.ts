import { describe, expect, it } from 'vitest';
import { pruneText, updateQuestion, updateToasts, type NamedUpdate } from './updates.ts';

const caddy: NamedUpdate = {
	status: 'available',
	image: 'caddy:2',
	name: 'caddy',
	version: '2.10.2'
};
const db: NamedUpdate = { status: 'available', image: 'postgres:16', name: 'db' };

describe('updateQuestion', () => {
	it('says the new version, or the image when it says none', () => {
		expect(updateQuestion([caddy], false)).toBe('New version found: 2.10.2.');
		expect(updateQuestion([db], false)).toBe('New version found for `postgres:16`.');
	});

	it("names each of a group's containers, those not already updating", () => {
		expect(updateQuestion([caddy, db], true)).toBe('New versions found: `caddy` 2.10.2, `db`.');
		expect(updateQuestion([caddy, { ...db, status: 'updating' }], true)).toBe(
			'New version found: `caddy` 2.10.2.'
		);
	});
});

describe('updateToasts', () => {
	const text = (t: { text: string }) => t.text;

	it('says each update that failed, and the images it could not check', () => {
		const toasts = updateToasts({
			checking: false,
			units: {
				'docker-caddy.service': { status: 'failed', image: 'caddy:2', error: 'pull denied' },
				'docker-db.service': { status: 'available', image: 'postgres:16' }
			},
			unchecked: [
				{ image: 'ghcr.io/me/app:1', error: 'login refused' },
				{ image: 'quay.io/x:2', error: 'not found' }
			]
		});
		expect(toasts.map(text)).toEqual([
			'Could not update `caddy`: pull denied.',
			'Could not check for updates: `ghcr.io/me/app:1` (login refused), `quay.io/x:2` (not found)'
		]);
		expect(toasts.map((t) => t.kind)).toEqual(['error', 'warn']);
	});

	it('says no images unchecked while a check is under way', () => {
		const unchecked = [{ image: 'quay.io/x:2', error: 'not found' }];
		expect(updateToasts({ checking: true, units: {}, unchecked })).toEqual([]);
	});

	it('says nothing when nothing is wrong', () => {
		expect(updateToasts({ checking: false, units: {}, unchecked: [] })).toEqual([]);
	});
});

describe('pruneText', () => {
	const image = (name: string | undefined, mb: number) => ({
		id: `sha256:${name ?? mb}`,
		engine: 'docker',
		name,
		size: mb << 20
	});

	it('names the images, counts those without a name, and says the most it frees', () => {
		expect(pruneText([image('nginx:1.25', 100), image(undefined, 30), image(undefined, 20)])).toBe(
			'This deletes `nginx:1.25` and 2 untagged images, freeing up to 150 MB.'
		);
		expect(pruneText([image(undefined, 50)])).toBe(
			'This deletes 1 untagged image, freeing up to 50.0 MB.'
		);
		const many = ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((n) => image(`${n}:1`, 1));
		expect(pruneText(many)).toBe(
			'This deletes `a:1`, `b:1`, `c:1`, `d:1`, `e:1`, and 2 more, freeing up to 7.00 MB.'
		);
	});

	it("says whose image it is, when in a user's own Podman", () => {
		const spare = image('nginx:1.25', 1);
		expect(pruneText([spare, { ...spare, user: 'alice' }])).toBe(
			'This deletes `nginx:1.25` and `nginx:1.25` of `alice`, freeing up to 2.00 MB.'
		);
	});

	it('names the build cache last', () => {
		const cache = { id: 'build-cache:docker', engine: 'docker', size: 50 << 20, buildCache: true };
		expect(pruneText([image('nginx:1.25', 100), image(undefined, 30), cache])).toBe(
			'This deletes `nginx:1.25`, 1 untagged image, and the build cache, freeing up to 180 MB.'
		);
		expect(pruneText([cache])).toBe('This deletes the build cache, freeing up to 50.0 MB.');
	});

	it('says why there is no list', () => {
		expect(pruneText([])).toBe('Nothing to clean up: every image is in use.');
		expect(pruneText('the server did not answer')).toBe(
			'Could not list the images: the server did not answer.'
		);
	});
});
