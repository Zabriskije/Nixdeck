// How this machine signs in and whether this browser is: /api/session, /api/login, /api/logout,
// /api/setup and /api/password.

import { because, noAnswer, sentence } from './errors.ts';
import { take } from './initial.ts';

/**
 * none: no sign-in; declared: a password the configuration sets; browser: one chosen here; proxy:
 * the sign-in of the proxy in front.
 */
export type Auth = 'none' | 'declared' | 'browser' | 'proxy';

/** Posts body as JSON and resolves with null when it worked, or with what went wrong; what is what it saves. */
async function post(path: string, body: object, what: string, refused: Record<number, string>) {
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
		return res.status === 500 ? because(`Could not save the ${what}`, error) : sentence(error);
	} catch {
		return sentence(noAnswer);
	}
}

// What the API says to a password where there is none: the page is older than the configuration.
const noPassword = 'no password here';

class Session {
	auth = $state<Auth>('none');
	/** No password chosen yet: the first visit chooses one. */
	setup = $state(false);
	/** Null until the server answers. */
	signedIn = $state<boolean | null>(null);
	/** The module's option that sets a declared password, when the server says. */
	option = $state('');
	/** Through the proxy: who signed in, and its page to sign out, when it has one. */
	user = $state('');
	logout = $state('');

	/** The app signs in with its own password, and keeps the browsers' sessions. */
	get password() {
		return this.auth === 'declared' || this.auth === 'browser';
	}

	/** Asks the server; while it does not answer, asks again every few seconds. */
	async check() {
		try {
			const body: {
				auth: Auth;
				setup: boolean;
				signedIn: boolean;
				option?: string;
				user?: string;
				logout?: string;
			} = take('session') ?? (await (await fetch('/api/session')).json());
			this.auth = body.auth;
			this.setup = body.setup;
			this.signedIn = body.signedIn;
			this.option = body.option ?? '';
			this.user = body.user ?? '';
			this.logout = body.logout ?? '';
		} catch {
			setTimeout(() => this.check(), 3000);
		}
	}

	async signIn(password: string) {
		const error = await post('/api/login', { password }, 'sign-in', {
			401: 'Wrong password.',
			404: noPassword
		});
		if (error === noPassword) return this.recheck();
		if (!error) this.signedIn = true;
		return error;
	}

	/** The way to sign in changed since the page loaded: shows the one there is now. */
	async recheck() {
		await this.check();
		return null;
	}

	/** Chooses the first password, with the code from the log, and signs in. */
	async setUp(code: string, password: string) {
		const error = await post('/api/setup', { code, password }, 'password', {
			401: 'Wrong code.',
			404: noPassword
		});
		if (error === noPassword) return this.recheck();
		if (!error) {
			this.setup = false;
			this.signedIn = true;
		}
		return error;
	}

	/** Changes a password chosen in the browser; the other browsers are signed out. */
	changePassword(current: string, password: string) {
		return post('/api/password', { current, password }, 'password', { 403: 'Wrong password.' });
	}

	async signOut() {
		if (this.auth === 'proxy') {
			if (this.logout) location.assign(this.logout);
			return;
		}
		await fetch('/api/logout', { method: 'POST' }).catch(() => {});
		this.signedIn = false;
	}

	/** The server refused a request for want of a sign-in: the session ran out. */
	expired() {
		if (this.auth !== 'none') this.signedIn = false;
	}
}

export const session = new Session();
