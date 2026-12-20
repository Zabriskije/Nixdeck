// Starting, stopping and restarting the containers, wherever the buttons are: one state for all.

import { SvelteMap } from 'svelte/reactivity';
import { act, type Action } from './api.ts';
import { RestartIcon, StartIcon, StopIcon } from './icons.ts';
import { toasts } from './toasts.svelte.ts';
import { displayName } from './units.ts';

/** The action waiting for systemd to take it, per service. */
export const pending = new SvelteMap<string, Action>();

const told = {
	start: { label: 'Start', icon: StartIcon },
	stop: { label: 'Stop', icon: StopIcon },
	restart: { label: 'Restart', icon: RestartIcon }
};

export async function run(name: string, action: Action) {
	pending.set(name, action);
	const error = await act(name, action);
	pending.delete(name);
	if (!error) return;
	const { label, icon } = told[action];
	toasts.say({
		key: `action:${name}`,
		kind: 'error',
		icon,
		text: `\`${displayName({ name })}\`: ${label} failed: ${error}`
	});
}
