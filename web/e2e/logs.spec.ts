// A container's log: its lines, the filter and the lines before.
import { expect, test } from './fixtures.ts';

test('the lines come, and the filter keeps those that match', async ({ page }) => {
	await page.goto('/containers/caddy');
	const lines = page.locator('.log-view .line');
	await expect(lines.first()).toBeVisible();
	const word = (await lines.last().locator('.text').innerText())
		.split(/\s+/)
		.find((w) => w.length > 4)!;
	await page.getByRole('textbox').fill(word);
	await expect(lines.first()).toBeVisible();
	for (const text of await lines.locator('.text').allInnerTexts()) {
		expect(text.toLowerCase()).toContain(word.toLowerCase());
	}
	await page.getByRole('textbox').fill('nothing-says-this');
	// It reads back only so far.
	await expect(page.getByText(/^No lines match in the latest 5.\d{3} lines\.$/)).toBeVisible();
	await page.getByRole('button', { name: 'Clear' }).click();
	await expect(lines.first()).toBeVisible();
});

test('scrolling to the top brings the lines before', async ({ page }) => {
	await page.goto('/containers/caddy');
	const lines = page.locator('.log-view .line');
	await expect(lines.first()).toBeVisible();
	const before = await lines.count();
	await page.locator('.log-lines-view').evaluate((box) => box.scrollTo(0, 0));
	await expect.poll(() => lines.count()).toBeGreaterThan(before);
});

test('the lines in view stay where they are when older ones come', async ({ page }) => {
	await page.goto('/containers/caddy');
	const lines = page.locator('.log-view .line');
	await expect(lines.first()).toBeVisible();
	// Near the top but not at it, where the browser may keep the place by itself too.
	const moved = await page.locator('.log-lines-view').evaluate(async (box) => {
		const top = (e: Element) => e.getBoundingClientRect().top;
		const moves: number[] = [];
		for (let i = 0; i < 3; i++) {
			box.scrollTop = 200;
			const edge = box.getBoundingClientRect().top;
			const line = [...box.querySelectorAll('.line')].find((l) => top(l) > edge)!;
			const [at, count] = [top(line), box.querySelectorAll('.line').length];
			// A page is many lines; the new ones come a few at a time.
			while (box.querySelectorAll('.line').length < count + 100)
				await new Promise((done) => setTimeout(done, 20));
			await new Promise((done) => setTimeout(done, 200));
			moves.push(Math.round(top(line) - at));
		}
		return moves;
	});
	for (const by of moved) expect(Math.abs(by), `moved by ${moved}`).toBeLessThanOrEqual(1);
});

test('the log scrolling leaves a tooltip open, the page scrolling closes it', async ({
	page,
	hasTouch
}) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/containers/caddy');
	await expect(page.locator('.log-view .line').first()).toBeVisible();
	await page.locator('.info-card .fact').last().hover();
	const tip = page.getByRole('tooltip').filter({ visible: true });
	await expect(tip).toHaveText('Uptime');
	await page.locator('.log-lines-view').evaluate((box) => box.scrollTo(0, 0));
	await page.waitForTimeout(300);
	await expect(tip).toBeVisible();
	await page.evaluate(() => document.dispatchEvent(new Event('scroll')));
	await expect(tip).toHaveCount(0);
});
