// The changes made in the stack editor and not applied yet, kept in the browser until a rebuild
// applies them or they are discarded.

import type { FileState } from '#lib/api.ts';

/** A file's changes: its text, and the one on disk it was changed from; its state; that it is
 *  deleted; or that it is new, with its text. */
export type Draft = {
	text?: string;
	base?: string;
	state?: FileState;
	deleted?: true;
	created?: true;
};

/** A new file's name, its container's too: a letter, then letters, digits, - and _ (as the server
 *  allows). */
export const validName = /^[A-Za-z][A-Za-z0-9_-]*$/;

/** A new file's text: its container, named as the file, to fill in. */
export const skeleton = (name: string) => `{ ... }:
{
  virtualisation.oci-containers.containers.${name} = {
    image = "";
  };
}
`;

const key = 'stack-drafts';

export function loadDrafts(): Record<string, Draft> {
	try {
		return JSON.parse(localStorage.getItem(key) ?? '{}');
	} catch {
		return {};
	}
}

export function storeDrafts(drafts: Record<string, Draft>) {
	if (Object.keys(drafts).length) localStorage.setItem(key, JSON.stringify(drafts));
	else localStorage.removeItem(key);
}
