// The changes made in the Stack Editor and not applied yet, kept in the browser until a rebuild
// applies them or they are discarded.

import type { FileState } from '#lib/api.ts';

/** A file's changes: its text, and the one on disk it was changed from; its state; or that it is
 *  deleted. */
export type Draft = { text?: string; base?: string; state?: FileState; deleted?: true };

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
