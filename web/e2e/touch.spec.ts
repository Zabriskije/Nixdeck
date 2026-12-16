// What a finger does: a tap is no hover, and holding shows a tooltip.
import { expect, test } from './fixtures.ts';

test.skip(({ hasTouch }) => !hasTouch, 'needs a touch screen');

const openTooltips = 'role=tooltip >> visible=true';

test('a tap leaves no tooltip open', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Switch theme' }).tap();
	await page.waitForTimeout(700);
	await expect(page.locator(openTooltips)).toHaveCount(0);
});

test('holding shows the tooltip, letting go hides it', async ({ page }) => {
	await page.goto('/');
	const theme = page.getByRole('button', { name: 'Switch theme' });
	await theme.dispatchEvent('pointerdown', { pointerType: 'touch', isPrimary: true });
	await expect(page.locator(openTooltips)).toHaveText('Switch theme');
	await theme.dispatchEvent('pointerup', { pointerType: 'touch', isPrimary: true });
	await expect(page.locator(openTooltips)).toHaveCount(0);
});
