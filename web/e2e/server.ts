// A server of a test's own, for what would change the shared one under the other tests: the first
// password, a rebuild.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { BINARY, TEST_PORT } from './data.ts';

export type Server = {
	origin: string;
	/** Its state folder, with settings.yaml in it. */
	dir: string;
	/** Resolves with the first match of pattern in the server's log. */
	logged: (pattern: RegExp) => Promise<string>;
	/** Closes pages first: one still open may be asking the server, and would log the refusal. */
	stop: (...pages: Page[]) => Promise<void>;
};

/** Starts the demo with args on a port of the worker's, and resolves once it answers. */
export async function startServer(worker: number, args: string[] = []): Promise<Server> {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sysdeck-e2e-'));
	const port = TEST_PORT - 20 + worker;
	const origin = `http://127.0.0.1:${port}`;
	const server = spawn(BINARY, [
		'-demo',
		'-listen',
		`127.0.0.1:${port}`,
		'-state-dir',
		dir,
		...args
	]);
	// A test that fails before stop would leave it holding the port for the next run.
	const leftover = () => server.kill();
	process.once('exit', leftover);
	let log = '';
	server.stderr.on('data', (chunk) => (log += chunk));
	const logged = (pattern: RegExp) =>
		new Promise<string>((resolve, reject) => {
			const look = () => {
				const found = pattern.exec(log);
				if (found) return resolve(found[1] ?? found[0]);
				if (server.exitCode !== null) return reject(new Error(`the server stopped: ${log}`));
				setTimeout(look, 50);
			};
			look();
		});
	await logged(/running at/);
	return {
		origin,
		dir,
		logged,
		stop: async (...pages) => {
			await Promise.all(pages.map((page) => page.close()));
			process.off('exit', leftover);
			server.kill();
			fs.rmSync(dir, { recursive: true, force: true });
		}
	};
}
