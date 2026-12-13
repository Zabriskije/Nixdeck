// Whether this browser is signed in, and signing in and out (/api/session, /api/login, /api/logout).

class Session {
	/** The server asks for a password. */
	login = $state(false);
	/** Null until the server answers. */
	signedIn = $state<boolean | null>(null);

	/** Asks the server; while it does not answer, asks again every few seconds. */
	async check() {
		try {
			const res = await fetch('/api/session');
			const body: { login: boolean; signedIn: boolean } = await res.json();
			this.login = body.login;
			this.signedIn = body.signedIn;
		} catch {
			setTimeout(() => this.check(), 3000);
		}
	}

	/** Resolves with null once signed in, or with what went wrong. */
	async signIn(password: string): Promise<string | null> {
		try {
			const res = await fetch('/api/login', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ password })
			});
			if (res.ok) {
				this.signedIn = true;
				return null;
			}
			if (res.status === 401) return 'Wrong password.';
			const body: { error?: string } | null = await res.json().catch(() => null);
			return body?.error ?? `Error ${res.status}.`;
		} catch {
			return 'The server did not answer.';
		}
	}

	async signOut() {
		await fetch('/api/logout', { method: 'POST' }).catch(() => {});
		this.signedIn = false;
	}

	/** The server refused a request for want of a sign-in: the session ran out. */
	expired() {
		if (this.login) this.signedIn = false;
	}
}

export const session = new Session();
