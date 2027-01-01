import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import Icons from 'unplugin-icons/vite';
import { defineConfig } from 'vitest/config';
import { readFileSync } from 'node:fs';

// The Go server's address in development (cmd/nixdeck, `-listen`).
const api = 'http://127.0.0.1:9898';

// With NIXDECK_DEV_PASSWORD=proxy (.env), Vite stands in for a proxy that signs in in front.
const proxyUser = process.env.NIXDECK_DEV_PASSWORD === 'proxy' ? 'dev' : undefined;

// The app's name and version are written once, in Go (internal/meta); the front end reads them from there.
const facts = readFileSync('../internal/meta/meta.go', 'utf8');
function fact(constant: string) {
	const value = new RegExp(`const ${constant} = "([^"]+)"`).exec(facts)?.[1];
	if (!value) throw new Error(`internal/meta/meta.go: no ${constant} constant`);
	return value;
}

// The first browsers with all the app draws with: anchor positioning (tooltips, selects, menus),
// the newest. They also keep light-dark() native: an older target rewrites it into variables that
// only follow the system's theme, never the one picked in the header.
const browsers = ['chrome125', 'edge125', 'firefox147', 'safari26'];
// The same as Lightning CSS reads them, a version as major << 16 | minor << 8.
const targets = Object.fromEntries(
	browsers.map((b) => {
		const [, browser, major, minor = '0'] = /^([a-z]+)(\d+)(?:\.(\d+))?$/.exec(b) ?? [];
		return [browser, (Number(major) << 16) | (Number(minor) << 8)];
	})
);

export default defineConfig({
	plugins: [
		sveltekit({
			// The build goes inside the Go binary (internal/ui). Every path that names no file gets
			// index.html, and the router here decides what shows.
			adapter: adapter({
				pages: '../internal/ui/dist',
				assets: '../internal/ui/dist',
				fallback: 'index.html'
			}),
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			}
		}),
		// defaultClass stamps every generated <svg>, so one app.css rule sizes them all.
		Icons({ compiler: 'svelte', defaultClass: 'icon' })
	],
	define: {
		__APP_NAME__: JSON.stringify(fact('Name')),
		__APP_VERSION__: JSON.stringify(fact('Version'))
	},
	build: { cssTarget: browsers },
	// Lightning CSS in development too, so the dev server adds the same prefixes as the build.
	css: { transformer: 'lightningcss', lightningcss: { targets } },
	server: {
		// The Host kept as the browser sent it: over plain http to another device's address the
		// browser sends no Sec-Fetch-Site, and the API's cross-origin check compares Origin to Host.
		proxy: {
			'/api': {
				target: api,
				changeOrigin: false,
				headers: proxyUser ? { 'Remote-User': proxyUser } : {}
			}
		}
	},
	test: {
		expect: { requireAssertions: true },
		environment: 'node',
		include: ['src/**/*.test.ts']
	}
});
