// The containers and their numbers, kept current by the server's event stream (/api/events).

import { untrack } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import type { Point, Sample, Unit, Updates } from './api.ts';
import { advance, extend } from './history.ts';
import { take } from './initial.ts';
import { SignInIcon } from './icons.ts';
import { muted } from './muted.svelte.ts';
import { failedToast } from './problems.ts';
import { session } from './session.svelte.ts';
import { shown } from './shown.svelte.ts';
import { settings } from './settings.svelte.ts';
import { toasts } from './toasts.svelte.ts';

class Live {
	units = new SvelteMap<string, Unit>();
	stats = $state.raw<Sample | null>(null);
	/** The machine and the containers over the last historySpan, oldest first. */
	history = $state.raw<Point[]>([]);
	/** What the last check for the images' updates found. */
	updates = $state.raw<Updates>({ checking: false, units: {} });
	/** The first list arrived. */
	ready = $state(false);
	/** How many alerts failed since the page opened. */
	failedAlerts = $state(0);

	#source: EventSource | null = null;
	#wanted = false;

	/**
	 * Opens the stream once. EventSource reconnects by itself after a dropped connection, and starts
	 * again from a snapshot; an answer other than the stream (signed out, or a proxy's error page)
	 * closes it for good, so then the session is checked and the stream opened again. What it reads
	 * is not tracked: called in an effect, the data it brings would otherwise open it again.
	 */
	connect() {
		untrack(() => this.#open());
	}

	#open() {
		this.#wanted = true;
		if (this.#source) return;
		this.#closeOnLeave();
		this.#seed();
		// The points the page carried are not sent again; on a reconnect the URL stays, and the
		// points since come again, which extend takes once.
		const last = this.history.at(-1);
		const source = new EventSource(last ? `/api/events?after=${last.t}` : '/api/events');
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
		source.addEventListener('history', (e) => {
			this.history = extend(this.history, JSON.parse(e.data));
		});
		source.addEventListener('updates', (e) => {
			this.updates = JSON.parse(e.data);
		});
		source.addEventListener('muted', (e) => {
			muted.set(JSON.parse(e.data));
		});
		source.addEventListener('settings', (e) => {
			settings.state = JSON.parse(e.data);
		});
		source.addEventListener('containers', (e) => {
			shown.state = JSON.parse(e.data);
		});
		// It says so once, as it happens: its channel keeps why in the settings.
		source.addEventListener('alertFailed', (e) => {
			const f: { id: string; name: string; error: string } = JSON.parse(e.data);
			this.failedAlerts++;
			toasts.say(failedToast(f, f.error));
		});
		// Another browser signed in: shown until closed, as it may not be the user.
		source.addEventListener('signIn', (e) => {
			const s: { id: string; browser: string; ip: string } = JSON.parse(e.data);
			toasts.say({
				key: `sign-in:${s.id}`,
				kind: 'warn',
				icon: SignInIcon,
				text: `New sign-in from ${s.ip} (${s.browser}).`,
				link: { href: '/settings/account', text: 'Sessions' }
			});
		});
		source.addEventListener('stats', (e) => {
			const s: Sample = JSON.parse(e.data);
			this.stats = s;
			const last = this.history.at(-1);
			if (last && s.t <= last.t) return;
			const point: Point = {
				t: s.t,
				system: s.system,
				temp: s.system.temp,
				unknown: s.system.unknown,
				containers: s.containers,
				units: s.units,
				states: s.states
			};
			this.history = advance(this.history, point);
		});
		this.#source = source;
	}

	#leaveWatched = false;
	/**
	 * Closed as the page goes away: cut by the browser instead, the stream would end in an error
	 * that checks the session, a request cut in turn (WebKit logs both). Back from the browser's
	 * cache, it opens again.
	 */
	#closeOnLeave() {
		if (this.#leaveWatched) return;
		this.#leaveWatched = true;
		const close = () => {
			this.#source?.close();
			this.#source = null;
		};
		// WebKit may cut it as the next page starts loading, before pagehide. A page still here a
		// moment later did not go (a link that opens another app): it opens again.
		addEventListener('beforeunload', () => {
			close();
			setTimeout(() => this.#wanted && this.connect(), 1000);
		});
		addEventListener('pagehide', close);
		addEventListener('pageshow', (e) => {
			if (e.persisted && this.#wanted) this.connect();
		});
	}

	/** Starts from what the page carries, while the stream opens. */
	#seed() {
		const list = take('units');
		if (!list) return;
		this.units.clear();
		for (const u of list) this.units.set(u.name, u);
		this.history = take('history') ?? [];
		this.stats = take('stats') ?? null;
		this.updates = take('updates') ?? this.updates;
		const off = take('muted');
		if (off) muted.set(off);
		settings.state = take('settings') ?? settings.state;
		shown.state = take('containers') ?? shown.state;
		this.ready = true;
	}

	disconnect() {
		this.#wanted = false;
		this.#source?.close();
		this.#source = null;
		this.ready = false;
	}
}

export const live = new Live();
