import type { Handle } from '@sveltejs/kit/hooks';
import inter from '#lib/assets/fonts/inter.woff2?url';
import geistMono from '#lib/assets/fonts/geist-mono.woff2?url';

// The fonts load with the page, not once the styles that name them come with the app.
const preload = [inter, geistMono]
	.map((href) => `<link rel="preload" href="${href}" as="font" type="font/woff2" crossorigin>`)
	.join('');

export const handle: Handle = ({ event, resolve }) =>
	resolve(event, {
		transformPageChunk: ({ html }) => html.replace('</head>', `${preload}</head>`)
	});
