// What a phone or Chrome reads to install the app: its name, and its icons (`just favicon`).
import { meta } from '#lib/meta.ts';
import { json } from '@sveltejs/kit';

export const prerender = true;

/** The dark theme's --color-bg, as in app.html. */
const background = '#181716';

export const GET = () =>
	json({
		name: meta.name,
		short_name: meta.name,
		id: '/',
		start_url: '/',
		display: 'standalone',
		background_color: background,
		theme_color: background,
		icons: [
			{ src: '/icon-192.png', sizes: '192x192', type: 'image/png' },
			{ src: '/icon-512.png', sizes: '512x512', type: 'image/png' },
			{ src: '/icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' }
		]
	});
