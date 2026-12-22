// Starting, stopping and restarting the containers, wherever the buttons are: one state for all.

import { SvelteMap } from 'svelte/reactivity';
import { act, type Action } from './api.ts';
import { because } from './errors.ts';
import { RestartIcon, StartIcon, StopIcon } from './icons.ts';
import { toasts } from './toasts.svelte.ts';
import { displayName } from './units.ts';

/** The action waiting for systemd to take it, per service. */
export const pending = new SvelteMap<string, Action>();

const icons = { start: StartIcon, stop: StopIcon, restart: RestartIcon };

export async function run(name: string, action: Action) {
	pending.set(name, action);
	const error = await act(name, action);
	pending.delete(name);
	if (!error) return;
	toasts.say({
		key: `action:${name}`,
		kind: 'error',
		icon: icons[action],
		text: because(`Could not ${action} \`${displayName({ name })}\``, error)
	});
}
