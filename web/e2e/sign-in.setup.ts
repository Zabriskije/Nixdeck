import { expect, test } from '@playwright/test';
import { TEST_PASSWORD, TEST_SESSION } from './data.ts';

test('sign in', async ({ page }) => {
	await page.goto('/');
	await page.getByPlaceholder('Password').fill(TEST_PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('link', { name: 'Home', exact: true })).toBeVisible();
	await page.context().storageState({ path: TEST_SESSION });
});
