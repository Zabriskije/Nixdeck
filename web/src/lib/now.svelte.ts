// The time, moving on every half minute: enough for uptimes and "ago".

class Now {
	current = $state(Date.now());

	constructor() {
		setInterval(() => (this.current = Date.now()), 30_000);
	}
}

export const now = new Now();

/**
 * The seconds since the moment iso names, moving with now: never below 0, as a moment newer than
 * the last tick would be.
 */
export const since = (iso: string) => Math.max(0, (now.current - Date.parse(iso)) / 1000);
