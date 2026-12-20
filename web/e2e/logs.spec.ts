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
	await expect(page.getByText('No lines match.')).toBeVisible();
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

test('the log scrolling leaves a tooltip open, the page scrolling closes it', async ({
	page,
	hasTouch
}) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/containers/caddy');
	await expect(page.locator('.log-view .line').first()).toBeVisible();
	await page.getByText('docker-caddy.service').hover();
	const tip = page.getByRole('tooltip').filter({ visible: true });
	await expect(tip).toHaveText('Container caddy');
	await page.locator('.log-lines-view').evaluate((box) => box.scrollTo(0, 0));
	await page.waitForTimeout(300);
	await expect(tip).toBeVisible();
	await page.evaluate(() => document.dispatchEvent(new Event('scroll')));
	await expect(tip).toHaveCount(0);
});
