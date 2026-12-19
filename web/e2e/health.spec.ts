// A container's health check: in its dot's tooltip, the containers' count and its page's notice.
import { expect, row, test } from './fixtures.ts';

test('an unhealthy container says so in its dot, the count and its page', async ({ page }) => {
	await page.goto('/');
	await row(page, 'vaultwarden').locator('.dot').first().hover();
	await expect(page.getByRole('tooltip').filter({ visible: true })).toHaveText(
		'Running, unhealthy'
	);
	await page.locator('.containers .running').hover();
	await expect(page.getByRole('tooltip').filter({ visible: true })).toContainText('1 unhealthy');

	await page.goto('/containers/vaultwarden');
	await expect(page.locator('.info-card .notice')).toHaveText(
		"Unhealthy: curl: (7) Failed to connect to localhost port 80 after 0 ms: Couldn't connect to server"
	);

	// A healthy one says nothing more.
	await page.goto('/containers/caddy');
	await expect(page.locator('.log-view .line').first()).toBeVisible();
	await expect(page.locator('.info-card .notice')).toHaveCount(0);
});
