// Where things sit and how big they are, measured: never a comparison of screenshots.
import type { Locator, Page } from '@playwright/test';
import { expect, holdBack, row, test } from './fixtures.ts';

const pages: [string, (page: Page) => Locator][] = [
	['/', (page) => page.getByRole('link', { name: 'caddy', exact: true })],
	['/containers/caddy', (page) => page.locator('.log-view .line').first()],
	['/containers/paperless', (page) => page.locator('.log-view .line').first()],
	['/stack', (page) => page.locator('.cm-content')],
	['/settings/account', (page) => page.getByText('This browser')]
];

for (const [path, loaded] of pages) {
	test(`${path} fits the window, from a phone up`, async ({ page }) => {
		for (const width of [320, 375, 768, 1024, 1440]) {
			await page.setViewportSize({ width, height: 800 });
			await page.goto(path);
			await expect(loaded(page)).toBeVisible();
			const spill = await page.evaluate(() => {
				const width = document.documentElement.clientWidth;
				const out = [...document.querySelectorAll('.card, header, main')].filter(
					(e) => e.getBoundingClientRect().right > width + 0.5
				);
				return { page: document.documentElement.scrollWidth - width, cards: out.length };
			});
			expect(spill, `at ${width}px`).toEqual({ page: 0, cards: 0 });
		}
	});
}

/** The distance between the centers of inner and outer, on each axis. */
async function offCenter(inner: Locator, outer: Locator) {
	const a = (await inner.boundingBox())!;
	const b = (await outer.boundingBox())!;
	return {
		x: Math.abs(a.x + a.width / 2 - (b.x + b.width / 2)),
		y: Math.abs(a.y + a.height / 2 - (b.y + b.height / 2))
	};
}

test('a placeholder spinner sits in the middle of what waits', async ({ page }) => {
	const file = await holdBack(page, /\/api\/folder\/[^/]+$/);
	await page.goto('/stack');
	const spinner = page.locator('.edit-file [role=status]');
	await expect(spinner).toBeVisible();
	const off = await offCenter(spinner, page.locator('.edit-file'));
	expect(off.x).toBeLessThan(2);
	expect(off.y).toBeLessThan(2);
	file();
	await expect(spinner).toHaveCount(0);
});

test('a filter that matches nothing keeps the columns and the card’s height', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	const card = page.locator('.card.containers');
	const columns = page.locator('.containers-table th');
	const height = (await card.boundingBox())!.height;
	const count = await columns.count();
	await page.getByRole('textbox').fill('nothing-is-called-this');
	await expect(page.getByText('No containers found.')).toBeVisible();
	await expect(columns).toHaveCount(count);
	expect((await card.boundingBox())!.height).toBeCloseTo(height, 0);
});

test('a chart’s tip stays inside the window at its edges', async ({ page, hasTouch }) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/');
	const chart = page.locator('.chart').first();
	await expect(chart.locator('path.line').first()).toBeVisible();
	const box = (await chart.boundingBox())!;
	const width = page.viewportSize()!.width;
	for (const x of [box.x + 1, box.x + box.width - 1]) {
		await page.mouse.move(x, box.y + box.height / 2);
		const tip = page.locator('.tip:popover-open').first();
		await expect(tip).toBeVisible();
		const t = (await tip.boundingBox())!;
		expect(t.x).toBeGreaterThanOrEqual(0);
		expect(t.x + t.width).toBeLessThanOrEqual(width);
	}
});

test('a pill beside a title leaves the title’s line as it is', async ({ page }) => {
	const line = async (file: string) => {
		await page.goto(`/stack?file=${file}`);
		const heading = page.getByRole('heading', { level: 2 });
		await expect(page.locator('.cm-content')).toBeVisible();
		const box = (await heading.boundingBox())!;
		const title = (await heading.locator('.title').boundingBox())!;
		return { height: box.height, title: title.y - box.y };
	};
	// grafana is Manual in the demo, caddy Autostart: only the first has a pill.
	expect(await line('grafana.nix')).toEqual(await line('caddy.nix'));
});

test('a group’s row, open, keeps the rows’ height, its containers’ dots after the arrow', async ({
	page
}) => {
	await page.goto('/');
	await row(page, 'paperless')
		.getByRole('button', { name: /Show paperless/ })
		.click();
	const height = async (name: string) => (await row(page, name).boundingBox())!.height;
	expect(await height('paperless')).toBe(await height('caddy'));
	expect(await height('paperless-db')).toBe(await height('caddy'));
	const dot = async (name: string) =>
		(await row(page, name).locator('.dot').first().boundingBox())!.x;
	const arrow = (await row(page, 'paperless-db').locator('.branch').boundingBox())!;
	expect(arrow.x).toBeCloseTo(await dot('caddy'), 0);
	expect(await dot('paperless-db')).toBeGreaterThan(arrow.x + arrow.width);
});

test('a tooltip that wraps is as wide as its widest line', async ({ page }) => {
	await page.goto('/');
	await row(page, 'jellyfin').getByRole('img', { name: 'Not managed' }).hover();
	const bubble = page.getByRole('tooltip').filter({ hasText: 'declared outside' });
	await expect(bubble).toBeVisible();
	const { box, line } = await bubble.evaluate((el) => {
		const range = document.createRange();
		range.selectNodeContents(el);
		const rects = [...range.getClientRects()];
		const s = getComputedStyle(el);
		// Scaled while it opens.
		const scale = el.getBoundingClientRect().width / (el as HTMLElement).offsetWidth;
		return {
			box: (el as HTMLElement).offsetWidth,
			line:
				(Math.max(...rects.map((r) => r.right)) - Math.min(...rects.map((r) => r.left))) / scale +
				parseFloat(s.paddingLeft) +
				parseFloat(s.paddingRight) +
				parseFloat(s.borderLeftWidth) +
				parseFloat(s.borderRightWidth)
		};
	});
	expect(box - line).toBeLessThan(2);
});
