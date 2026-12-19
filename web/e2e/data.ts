// Made-up data in e2e/data/, for the browser tests and for trying a change in the app
// (`just dev-test`, which serves it): the server's state folder and the hash of a known password. The containers,
// their numbers, logs and files come from `sysdeck -demo`. Always made from nothing, never copied
// from a real machine. With `--if-missing`, data already there is left as it is.
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

export const TEST_DIR = path.resolve(import.meta.dirname, 'data');
export const TEST_PORT = 9897;
export const TEST_PASSWORD = 'icanhasvrystrongpawssword';
/** The signed-in browser the tests start from, written by sign-in.setup.ts. */
export const TEST_SESSION = path.join(TEST_DIR, 'session.json');
/** The binary `just build` makes: the tests run the app as it ships. */
export const BINARY = path.resolve(import.meta.dirname, '../../bin/sysdeck');

/** The server's flags on the test data, signed in with TEST_PASSWORD. */
export const serverArgs = (port = TEST_PORT) => [
	'-demo',
	'-listen',
	`127.0.0.1:${port}`,
	'-state-dir',
	path.join(TEST_DIR, 'state'),
	'-password-file',
	path.join(TEST_DIR, 'declared')
];

function make() {
	if (!fs.existsSync(BINARY)) throw new Error(`${BINARY} is missing: run \`just build\` first`);
	fs.rmSync(TEST_DIR, { recursive: true, force: true });
	fs.mkdirSync(path.join(TEST_DIR, 'state'), { recursive: true });
	const hash = execFileSync(BINARY, ['hash-password'], { input: TEST_PASSWORD + '\n' });
	fs.writeFileSync(path.join(TEST_DIR, 'declared'), hash);
}

if (import.meta.main) {
	if (!process.argv.includes('--if-missing') || !fs.existsSync(path.join(TEST_DIR, 'declared'))) {
		make();
	}
	console.log(`Test data in ${TEST_DIR}; the password is ${TEST_PASSWORD}`);
	if (process.argv.includes('--serve')) {
		const server = spawn(BINARY, serverArgs(), { stdio: 'inherit' });
		for (const signal of ['SIGINT', 'SIGTERM'] as const)
			process.on(signal, () => server.kill(signal));
		server.on('exit', (code) => process.exit(code ?? 0));
	}
}
