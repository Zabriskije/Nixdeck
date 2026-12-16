import { expect, test } from './fixtures.ts';

test('the theme picked stays after a reload', async ({ page }) => {
	await page.goto('/');
	const scheme = () => page.evaluate(() => document.documentElement.style.colorScheme);
	expect(await scheme()).toBe('');
	await page.getByRole('button', { name: 'Switch theme' }).click();
	expect(await scheme()).toBe('dark');
	await page.getByRole('button', { name: 'Switch theme' }).click();
	expect(await scheme()).toBe('light');
	await page.reload();
	expect(await scheme()).toBe('light');
});
