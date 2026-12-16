// How this machine signs in and whether this browser is: /api/session, /api/login, /api/logout,
// /api/setup and /api/password.

import { take } from './initial.ts';

/** none: no sign-in; declared: a password the configuration sets; browser: one chosen here. */
export type Auth = 'none' | 'declared' | 'browser';

/** Posts body as JSON and resolves with null when it worked, or with what went wrong. */
async function post(path: string, body: object, refused: Record<number, string>) {
	try {
		const res = await fetch(path, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body)
		});
		if (res.ok) return null;
		if (refused[res.status]) return refused[res.status];
		const answer: { error?: string } | null = await res.json().catch(() => null);
		const error = answer?.error ?? `error ${res.status}`;
		return error[0].toUpperCase() + error.slice(1) + '.';
	} catch {
		return 'The server did not answer.';
	}
}

class Session {
	auth = $state<Auth>('none');
	/** No password chosen yet: the first visit chooses one. */
	setup = $state(false);
	/** Null until the server answers. */
	signedIn = $state<boolean | null>(null);

	/** Asks the server; while it does not answer, asks again every few seconds. */
	async check() {
		try {
			const body: { auth: Auth; setup: boolean; signedIn: boolean } =
				take('session') ?? (await (await fetch('/api/session')).json());
			this.auth = body.auth;
			this.setup = body.setup;
			this.signedIn = body.signedIn;
		} catch {
			setTimeout(() => this.check(), 3000);
		}
	}

	async signIn(password: string) {
		const error = await post('/api/login', { password }, { 401: 'Wrong password.' });
		if (!error) this.signedIn = true;
		return error;
	}

	/** Chooses the first password, with the code from the log, and signs in. */
	async setUp(code: string, password: string) {
		const error = await post('/api/setup', { code, password }, { 401: 'Wrong code.' });
		if (!error) {
			this.setup = false;
			this.signedIn = true;
		}
		return error;
	}

	/** Changes a password chosen in the browser; the other browsers are signed out. */
	changePassword(current: string, password: string) {
		return post('/api/password', { current, password }, { 403: 'Wrong password.' });
	}

	async signOut() {
		await fetch('/api/logout', { method: 'POST' }).catch(() => {});
		this.signedIn = false;
	}

	/** The server refused a request for want of a sign-in: the session ran out. */
	expired() {
		if (this.auth !== 'none') this.signedIn = false;
	}
}

export const session = new Session();
