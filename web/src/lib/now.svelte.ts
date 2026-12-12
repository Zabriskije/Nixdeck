// The time, moving on every half minute: enough for uptimes and "ago".

class Now {
	current = $state(Date.now());

	constructor() {
		setInterval(() => (this.current = Date.now()), 30_000);
	}
}

export const now = new Now();
