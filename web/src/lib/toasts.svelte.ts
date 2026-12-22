// What went wrong or needs a look, at the top of the page: a button or an icon never holds it, as a
// finger cannot hover. An action's error stays until closed; a state's stays while it lasts.

import type { IconComponent } from './icons.ts';

export type Toast = {
	/** One per problem: a toast with the same key takes the place of the one shown. */
	key: string;
	kind: 'error' | 'warn';
	/** The icon of what it is about, else the alert's. Names between backticks show as code. */
	icon?: IconComponent;
	text: string;
	/** A page to go to about it, after the text. */
	link?: { href: string; text: string };
};

/** The most shown at once: a new one pushes out the oldest. */
const most = 3;

class Toasts {
	shown = $state.raw<Toast[]>([]);
	/** The states' toasts closed, or pushed out, while their problem lasts. */
	#gone = new Set<string>();
	/** The toasts each state holds now, by key. */
	#held = new Map<string, Map<string, Toast>>();

	/** An action's error: shown until closed. */
	say(toast: Toast) {
		this.#put([toast]);
	}

	/**
	 * A state's problems, all of them each time it changes: each one is shown while it lasts, and
	 * once closed comes back only when it ends and starts again, or by remind.
	 */
	hold(state: string, toasts: Toast[]) {
		const now = new Map(toasts.map((t) => [t.key, t]));
		const before = [...(this.#held.get(state)?.keys() ?? [])];
		for (const key of before) if (!now.has(key)) this.#gone.delete(key);
		this.#held.set(state, now);
		const ended = before.filter((key) => !now.has(key));
		const shown = this.shown.filter((t) => !ended.includes(t.key));
		// One shown keeps its place, with its text as it is now.
		const kept = shown.map((t) => toasts.find((n) => n.key === t.key) ?? t);
		const fresh = toasts.filter(
			(t) => !this.#gone.has(t.key) && !kept.some((k) => k.key === t.key)
		);
		this.shown = kept;
		this.#put(fresh);
	}

	/** Shows again the state's toasts closed while their problem lasts: on a page they are about. */
	remind(state: string) {
		const again = [...(this.#held.get(state)?.values() ?? [])].filter((t) => this.#gone.has(t.key));
		for (const t of again) this.#gone.delete(t.key);
		if (again.length) this.#put(again);
	}

	close(key: string) {
		if (this.#isHeld(key)) this.#gone.add(key);
		this.shown = this.shown.filter((t) => t.key !== key);
	}

	#put(toasts: Toast[]) {
		const keys = new Set(toasts.map((t) => t.key));
		const all = [...this.shown.filter((t) => !keys.has(t.key)), ...toasts];
		for (const t of all.slice(0, -most)) if (this.#isHeld(t.key)) this.#gone.add(t.key);
		this.shown = all.slice(-most);
	}

	#isHeld(key: string): boolean {
		return [...this.#held.values()].some((keys) => keys.has(key));
	}
}

export const toasts = new Toasts();
