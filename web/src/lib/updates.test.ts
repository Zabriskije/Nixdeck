import { describe, expect, it } from 'vitest';
import { checkTip, pruneText, updateQuestion, updateTip, type NamedUpdate } from './updates.ts';

const caddy: NamedUpdate = {
	status: 'available',
	image: 'caddy:2',
	name: 'caddy',
	version: '2.10.2'
};
const db: NamedUpdate = { status: 'available', image: 'postgres:16', name: 'db' };

describe('updateTip', () => {
	it('names the images found', () => {
		expect(updateTip([caddy])).toBe('Update available: `caddy:2`');
		expect(updateTip([caddy, db, { ...caddy, name: 'proxy' }])).toBe(
			'Updates available: `caddy:2`, `postgres:16`'
		);
	});

	it('says an update under way first, then a failure', () => {
		const failed = { ...db, status: 'failed', error: 'pull denied' } as const;
		expect(updateTip([{ ...caddy, status: 'updating' }, failed])).toBe('Updating `caddy:2`…');
		expect(updateTip([caddy, failed])).toBe('Update failed: pull denied');
		expect(updateTip([caddy], 'no update to take')).toBe('Update failed: no update to take');
	});
});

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

describe('checkTip', () => {
	const base = { checking: false, refused: '' };
	it('says what it could not check, and why', () => {
		expect(checkTip(base)).toBe('Check for updates');
		const unchecked = [
			{ image: 'ghcr.io/me/app:1', error: 'login refused' },
			{ image: 'quay.io/x:2', error: 'not found' }
		];
		expect(checkTip({ ...base, unchecked })).toBe(
			'Could not check for updates: `ghcr.io/me/app:1` (login refused), `quay.io/x:2` (not found)'
		);
	});

	it('says a check under way first, then a refusal', () => {
		expect(checkTip({ checking: true, refused: 'x' })).toBe('Checking for updates…');
		expect(checkTip({ ...base, refused: 'the server did not answer' })).toBe(
			'Could not check for updates: the server did not answer'
		);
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
			'Deletes `nginx:1.25` and 2 untagged images, freeing up to 150 MB.'
		);
		expect(pruneText([image(undefined, 50)])).toBe(
			'Deletes 1 untagged image, freeing up to 50.0 MB.'
		);
		const many = ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((n) => image(`${n}:1`, 1));
		expect(pruneText(many)).toBe(
			'Deletes `a:1`, `b:1`, `c:1`, `d:1`, `e:1`, and 2 more, freeing up to 7.00 MB.'
		);
	});

	it('says why there is no list', () => {
		expect(pruneText([])).toBe('Nothing to clean up: every image is in use.');
		expect(pruneText('the server did not answer')).toBe(
			'Could not list the images: the server did not answer.'
		);
	});
});
