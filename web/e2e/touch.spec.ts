// What a finger does: a tap is no hover.
import { expect, test } from './fixtures.ts';

test.skip(({ hasTouch }) => !hasTouch, 'needs a touch screen');

const openTooltips = 'role=tooltip >> visible=true';

test('a tap leaves no tooltip open', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Switch theme' }).tap();
	await page.waitForTimeout(700);
	await expect(page.locator(openTooltips)).toHaveCount(0);
});

test('the mouse a phone makes up after a link preview opens no tooltip', async ({ page }) => {
	await page.goto('/');
	await page
		.getByRole('button', { name: 'Switch theme' })
		.dispatchEvent('pointerenter', { pointerType: 'mouse', isPrimary: true });
	await page.waitForTimeout(700);
	await expect(page.locator(openTooltips)).toHaveCount(0);
});
