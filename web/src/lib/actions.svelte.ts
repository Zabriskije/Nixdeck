// Starting, stopping and restarting the containers, wherever the buttons are: one state for all.

import { SvelteMap } from 'svelte/reactivity';
import { act, type Action } from './api.ts';

/** The action waiting for systemd to take it, per service. */
export const pending = new SvelteMap<string, Action>();
/** The last action refused, and why, per service, for a few seconds. */
export const refused = new SvelteMap<string, { action: Action; error: string }>();

export async function run(name: string, action: Action) {
	pending.set(name, action);
	refused.delete(name);
	const error = await act(name, action);
	pending.delete(name);
	if (!error) return;
	refused.set(name, { action, error });
	setTimeout(() => {
		if (refused.get(name)?.error === error) refused.delete(name);
	}, 6000);
}
