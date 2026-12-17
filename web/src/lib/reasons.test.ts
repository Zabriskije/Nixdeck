import { describe, expect, it } from 'vitest';
import { neededBy, unmanaged } from './reasons.ts';

describe('unmanaged', () => {
	it('names the function hiding the containers', () => {
		expect(unmanaged({ reason: 'conditional', mk: 'mkMerge' })).toBe(
			"Uses `mkMerge`: Sysdeck can't tell which containers it declares. Declare them plainly."
		);
	});

	it('names the other file, or says it is outside the folder', () => {
		expect(unmanaged({ reason: 'shared', container: 'web', file: 'caddy.nix' })).toBe(
			'`web` is also declared in `caddy.nix`: rename one, or remove it from a file.'
		);
		expect(unmanaged({ reason: 'shared', container: 'web' })).toBe(
			'`web` is also declared outside the stack folder: rename one, or remove it from a file.'
		);
	});

	it('tells how to fix a container needing one outside the file', () => {
		expect(
			unmanaged({ reason: 'dependsOutside', container: 'web', needs: 'db', file: 'db.nix' })
		).toBe('`web` needs `db`, in `db.nix`: put them in one file, as a group.');
		expect(unmanaged({ reason: 'dependsOutside', container: 'web', needs: 'db' })).toBe(
			'`web` needs `db`, declared outside the stack folder: move `db` into this file.'
		);
	});
});

describe('neededBy', () => {
	it('names each container needing the file, with where it is', () => {
		expect(neededBy([{ name: 'app', file: 'app.nix' }, { name: 'jellyfin' }])).toBe(
			'Needed by `app` (`app.nix`), `jellyfin` (outside the stack folder): Disabled would break the rebuild.'
		);
	});
});
