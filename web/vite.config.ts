import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import Icons from 'unplugin-icons/vite';
import { defineConfig } from 'vitest/config';
import { readFileSync } from 'node:fs';

// The Go server's address in development (cmd/sysdeck, `-listen`).
const api = 'http://127.0.0.1:9898';

// The app's name is written once, in Go (internal/meta); the front end reads it from there.
const name = /const Name = "([^"]+)"/.exec(readFileSync('../internal/meta/meta.go', 'utf8'))?.[1];
if (!name) throw new Error('internal/meta/meta.go: no Name constant');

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
	define: { __APP_NAME__: JSON.stringify(name) },
	// Browsers that read light-dark() natively: an older target rewrites it into variables that only
	// follow the system's theme, never the one picked in the header.
	build: { cssTarget: ['chrome123', 'edge123', 'firefox120', 'safari17.5'] },
	server: {
		// The Host kept as the browser sent it: over plain http to another device's address the
		// browser sends no Sec-Fetch-Site, and the API's cross-origin check compares Origin to Host.
		proxy: { '/api': { target: api, changeOrigin: false } }
	},
	test: {
		expect: { requireAssertions: true },
		environment: 'node',
		include: ['src/**/*.test.ts']
	}
});
