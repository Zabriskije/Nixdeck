// Starting, stopping and restarting a container from its row.
import { button, expect, owned, row, test } from './fixtures.ts';

test.describe.configure({ mode: 'serial' });

test('a container stops and starts again', async ({ page }) => {
	await page.goto('/');
	const unit = row(page, owned().acted);
	await button(unit, 'Stop').click();
	await expect(button(unit, 'Start')).toBeVisible();
	await expect(unit).toHaveClass(/idle/);
	await button(unit, 'Start').click();
	await expect(button(unit, 'Stop')).toBeVisible();
	await expect(unit).not.toHaveClass(/idle/);
});

test('a container that refuses to restart says so in a toast, until it is closed', async ({
	page
}) => {
	await page.goto('/');
	await button(row(page, 'immich'), 'Restart').click();
	const toast = page.getByRole('alert').filter({ hasText: 'Could not restart' });
	await expect(toast).toContainText('immich');
	await toast.getByRole('button', { name: 'Close' }).click();
	await expect(toast).toHaveCount(0);
});

test('a stopped container shows stopped on its own page too', async ({ page }) => {
	await page.goto(`/containers/${owned().acted}`);
	const actions = page.locator('main');
	await button(actions, 'Stop').click();
	await expect(button(actions, 'Start')).toBeVisible();
	await page.goto('/');
	await expect(row(page, owned().acted)).toHaveClass(/idle/);
	await button(row(page, owned().acted), 'Start').click();
	await expect(button(row(page, owned().acted), 'Stop')).toBeVisible();
});
