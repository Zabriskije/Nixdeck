import { expect, it } from 'vitest';
import { shownLinks } from './links.ts';

const links = {
	'docker-gitea.service': { url: 'https://git.example.com' },
	'docker-db.service': { url: 'http://db.lan', text: 'Admin' }
};

it('leaves a container’s only link with no text to its icon', () => {
	expect(shownLinks(['docker-gitea.service', 'docker-none.service'], links)).toEqual([
		{ unit: 'docker-gitea.service', label: undefined, href: 'https://git.example.com' }
	]);
	expect(shownLinks(['docker-db.service'], links)[0].label).toBe('Admin');
	expect(shownLinks(['docker-none.service'], links)).toEqual([]);
});

it('says whose each is when there are several', () => {
	expect(
		shownLinks(['docker-db.service', 'docker-gitea.service'], links).map((l) => l.label)
	).toEqual(['Admin', 'gitea']);
});

it('says a group’s by the group’s name', () => {
	const target = 'docker-compose-paperless-root.target';
	const all = { ...links, [target]: { url: 'https://docs.example.com' } };
	expect(shownLinks([target, 'docker-gitea.service'], all).map((l) => l.label)).toEqual([
		'paperless',
		'gitea'
	]);
});
