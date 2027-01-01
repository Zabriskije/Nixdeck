// Writes every icon in static/ from the brand's one SVG: `just favicon`, after that changes. As it
// is drawn, a squircle, but where the system cuts the shape itself (iOS, Android): there its
// background fills the square.
import { chromium } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';

const WEB = path.dirname(import.meta.dirname);
const OUT = path.join(WEB, 'static');

const drawn = fs.readFileSync(path.join(WEB, 'src/lib/assets/brand/nixdeck-favicon.svg'), 'utf8');
/** From the <svg> on: in a page, what an editor writes before it does not belong. */
const icon = drawn.slice(drawn.indexOf('<svg'));

const background = /<\w+[^>]*\bid="squircle"[^>]*>/.exec(icon)?.[0];
const color = background && /\bfill="([^"]+)"/.exec(background)?.[1];
if (!color) throw new Error('nixdeck-favicon.svg: no shape with the id "squircle" and a fill');
/** Larger than the drawing, which cuts it. */
const filled = icon.replace(
	background,
	`<rect x="-100%" y="-100%" width="300%" height="300%" fill="${color}"/>`
);

/** Android may keep only the circle in the middle, 80% wide: a little smaller, the mark's corners
 *  stay inside it. */
const maskable = filled.replace(/viewBox="0 0 ([\d.]+) ([\d.]+)"/, (_, w, h) => {
	const room = 0.03;
	return `viewBox="${-w * room} ${-h * room} ${w * (1 + 2 * room)} ${h * (1 + 2 * room)}"`;
});
if (maskable === filled) throw new Error('nixdeck-favicon.svg: no viewBox from 0 0');

const browser = await chromium.launch();
const page = await browser.newPage();

async function png(svg: string, size: number) {
	await page.setViewportSize({ width: size, height: size });
	await page.setContent(
		`<style>body{margin:0}svg{display:block;width:100vw;height:100vh}</style>${svg}`
	);
	return page.screenshot({ omitBackground: true });
}

/** An ICO is a list of images, which may be PNGs. */
function ico(images: { size: number; data: Buffer }[]) {
	const head = Buffer.alloc(6 + 16 * images.length);
	head.writeUInt16LE(1, 2);
	head.writeUInt16LE(images.length, 4);
	let offset = head.length;
	images.forEach(({ size, data }, i) => {
		const at = 6 + 16 * i;
		head.writeUInt8(size, at);
		head.writeUInt8(size, at + 1);
		head.writeUInt16LE(1, at + 4);
		head.writeUInt16LE(32, at + 6);
		head.writeUInt32LE(data.length, at + 8);
		head.writeUInt32LE(offset, at + 12);
		offset += data.length;
	});
	return Buffer.concat([head, ...images.map((i) => i.data)]);
}

const small = [];
for (const size of [16, 32, 48]) small.push({ size, data: await png(icon, size) });

const files: Record<string, string | Buffer> = {
	'favicon.svg': icon,
	'favicon.ico': ico(small),
	'apple-touch-icon.png': await png(filled, 180),
	'icon-maskable-512.png': await png(maskable, 512),
	'icon-192.png': await png(icon, 192),
	'icon-512.png': await png(icon, 512)
};
await browser.close();

fs.mkdirSync(OUT, { recursive: true });
for (const [name, data] of Object.entries(files)) fs.writeFileSync(path.join(OUT, name), data);
