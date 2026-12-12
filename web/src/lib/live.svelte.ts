// The services and their numbers, kept current by the server's event stream (/api/events).

import { SvelteMap } from 'svelte/reactivity';
import type { Sample, Unit } from './api.ts';

class Live {
	units = new SvelteMap<string, Unit>();
	stats = $state.raw<Sample | null>(null);
	/** The first list arrived. */
	ready = $state(false);

	#source: EventSource | null = null;

	/** Opens the stream once; EventSource reconnects by itself and starts again from a snapshot. */
	connect() {
		if (this.#source) return;
		const source = new EventSource('/api/events');
		source.addEventListener('snapshot', (e) => {
			const list: Unit[] = JSON.parse(e.data);
			this.units.clear();
			for (const u of list) this.units.set(u.name, u);
			this.ready = true;
		});
		source.addEventListener('unit', (e) => {
			const u: Unit = JSON.parse(e.data);
			this.units.set(u.name, u);
		});
		source.addEventListener('removed', (e) => {
			this.units.delete(JSON.parse(e.data).name);
		});
		source.addEventListener('stats', (e) => {
			this.stats = JSON.parse(e.data);
		});
		this.#source = source;
	}
}

export const live = new Live();
