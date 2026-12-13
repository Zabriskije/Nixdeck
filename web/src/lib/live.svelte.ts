// The containers and their numbers, kept current by the server's event stream (/api/events).

import { SvelteMap } from 'svelte/reactivity';
import type { Sample, Unit } from './api.ts';
import { session } from './session.svelte.ts';

class Live {
	units = new SvelteMap<string, Unit>();
	stats = $state.raw<Sample | null>(null);
	/** The first list arrived. */
	ready = $state(false);

	#source: EventSource | null = null;
	#wanted = false;

	/**
	 * Opens the stream once. EventSource reconnects by itself after a dropped connection, and starts
	 * again from a snapshot; an answer other than the stream (signed out, or a proxy's error page)
	 * closes it for good, so then the session is checked and the stream opened again.
	 */
	connect() {
		this.#wanted = true;
		if (this.#source) return;
		const source = new EventSource('/api/events');
		source.addEventListener('error', () => {
			if (source.readyState !== EventSource.CLOSED) return;
			this.#source = null;
			session.check().then(() => {
				if (session.signedIn) setTimeout(() => this.#wanted && this.connect(), 3000);
			});
		});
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
		source.addEventListener('stats', (e) => {
			this.stats = JSON.parse(e.data);
		});
		this.#source = source;
	}

	disconnect() {
		this.#wanted = false;
		this.#source?.close();
		this.#source = null;
		this.ready = false;
	}
}

export const live = new Live();
