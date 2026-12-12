import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// The Go server's address in development (cmd/sysdeck, `-listen`).
const api = 'http://127.0.0.1:9898';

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
		})
	],
	server: {
		proxy: { '/api': api }
	}
});
