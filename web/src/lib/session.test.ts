import { afterEach, describe, expect, it, vi } from 'vitest';
import { session } from './session.svelte.ts';

/** Answers each path with its status and body. */
function serve(answers: Record<string, [number, object?]>) {
	vi.stubGlobal('fetch', async (path: string) => {
		const [status, body] = answers[path];
		return new Response(body ? JSON.stringify(body) : null, { status });
	});
}

afterEach(() => vi.unstubAllGlobals());

describe('session', () => {
	it('shows the way to sign in there is now, when the password is gone', async () => {
		session.auth = 'browser';
		session.signedIn = false;
		serve({
			'/api/login': [404, { error: 'no login on this machine' }],
			'/api/session': [200, { auth: 'proxy', setup: false, signedIn: false }]
		});
		expect(await session.signIn('hunter22')).toBeNull();
		expect(session.auth).toBe('proxy');
		expect(session.signedIn).toBe(false);
	});

	it('says a wrong password', async () => {
		session.auth = 'browser';
		serve({ '/api/login': [401, { error: 'wrong password' }] });
		expect(await session.signIn('nope')).toBe('Wrong password.');
	});
});
