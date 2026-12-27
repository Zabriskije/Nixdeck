// What shows after the containers' names (their ports, their links), from the page and the event
// stream: one state for every table and title.

import { setContainersShown, type ContainersShown } from './api.ts';

class Shown {
	state = $state.raw<ContainersShown>({
		showPorts: true,
		newTab: true,
		links: {}
	});

	/** Changes what shows; as it was again if refused, and resolves with why. */
	async change(change: Partial<Omit<ContainersShown, 'links'>>): Promise<string | null> {
		const before = this.state;
		this.state = { ...before, ...change };
		const error = await setContainersShown(this.state);
		if (error) this.state = before;
		return error;
	}
}

export const shown = new Shown();
