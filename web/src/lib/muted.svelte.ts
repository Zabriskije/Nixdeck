// The containers whose alerts are off, from the page and the event stream: one state for every
// button.

import { SvelteSet } from 'svelte/reactivity';
import { setMuted } from './api.ts';
import { because } from './errors.ts';
import { AlertsOnIcon } from './icons.ts';
import { toasts } from './toasts.svelte.ts';
import { displayName } from './units.ts';

class Muted {
	/** The containers' services whose alerts are off. */
	units = new SvelteSet<string>();
	/** The list arrived: the app has alerts. */
	ready = $state(false);

	/** Takes the server's list. */
	set(list: string[]) {
		this.units.clear();
		for (const u of list) this.units.add(u);
		this.ready = true;
	}

	/** All of units have their alerts off. */
	all(units: string[]): boolean {
		return units.length > 0 && units.every((u) => this.units.has(u));
	}

	/** Turns the alerts of name's units off, or on when all are off; as it was again if refused. */
	async toggle(name: string, units: string[]) {
		const muted = !this.all(units);
		const before = units.filter((u) => this.units.has(u));
		for (const u of units) {
			if (muted) this.units.add(u);
			else this.units.delete(u);
		}
		const error = await setMuted(units, muted);
		if (!error) return;
		for (const u of units) this.units.delete(u);
		for (const u of before) this.units.add(u);
		toasts.say({
			key: `alerts:${name}`,
			kind: 'error',
			icon: AlertsOnIcon,
			text: because(
				`Could not turn ${muted ? 'off' : 'on'} alerts for \`${displayName({ name })}\``,
				error
			)
		});
	}
}

export const muted = new Muted();
