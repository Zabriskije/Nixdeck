// Every page opens and shows what it is for, without an error.
import { expect, row, test } from './fixtures.ts';

test('home', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	await expect(page.locator('svg path.line').first()).toBeVisible();
});

test('a container', async ({ page }) => {
	await page.goto('/containers/caddy');
	await expect(page.getByRole('heading', { name: 'caddy' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Live Logs' })).toBeVisible();
	await expect(page.locator('.line').first()).toBeVisible();
});

test('a container that is not there', async ({ page }) => {
	await page.goto('/containers/nope');
	await expect(page.getByText('No container named “nope”.')).toBeVisible();
});

test('the Stack Editor', async ({ page }) => {
	await page.goto('/stack');
	await expect(page.getByRole('heading', { name: 'Stack Editor' })).toBeVisible();
	await expect(page.locator('.cm-content')).toContainText('virtualisation.oci-containers');
	await expect(page.getByRole('button', { name: 'Rebuild', exact: true })).toBeEnabled();
});

test('a file Disabled stays in the list, and opens in the Stack Editor', async ({ page }) => {
	await page.goto('/');
	const homepage = row(page, 'homepage');
	await expect(homepage.getByText('Disabled', { exact: true })).toBeVisible();
	await homepage.getByRole('link', { name: 'homepage', exact: true }).click();
	await expect(page).toHaveURL(/\/stack\?file=homepage\.nix$/);
	await expect(page.locator('.cm-content')).toContainText('homepage-web');
});

test('a container not managed, or in a file to fix, says so after its name', async ({ page }) => {
	await page.goto('/');
	await expect(row(page, 'jellyfin').getByRole('img', { name: 'Not managed' })).toBeVisible();
	await expect(row(page, 'ntfy').getByRole('img', { name: 'Notice' })).toBeVisible();
	await expect(row(page, 'caddy').getByRole('img', { name: /Notice|Not managed/ })).toHaveCount(0);
});

test('a group is one row, which opens its containers under it', async ({ page }) => {
	await page.goto('/');
	await expect(row(page, 'paperless-db')).toHaveCount(0);
	await row(page, 'paperless').getByRole('button', { name: 'Show paperless’s containers' }).click();
	await expect(row(page, 'paperless-db')).toBeVisible();
	await expect(row(page, 'paperless-web')).toBeVisible();
	await row(page, 'paperless').getByRole('button', { name: 'Hide paperless’s containers' }).click();
	await expect(row(page, 'paperless-db')).toHaveCount(0);
});

test('a group’s page, with its containers’ logs together', async ({ page }) => {
	await page.goto('/containers/paperless');
	await expect(page.getByRole('heading', { name: 'paperless' })).toBeVisible();
	await expect(page.getByText('docker-compose-paperless-root.target')).toBeVisible();
	await expect(page.locator('.line .from', { hasText: 'paperless-db' }).first()).toBeVisible();
	await expect(page.locator('.line .from', { hasText: 'paperless-web' }).first()).toBeVisible();
});

test('the settings', async ({ page }) => {
	await page.goto('/settings');
	await expect(page).toHaveURL(/\/settings\/account$/);
	await expect(page.getByRole('heading', { name: 'Active Sessions' })).toBeVisible();
	await expect(page.getByText('This browser')).toBeVisible();
});

test('from one page to another without reloading', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('link', { name: 'caddy', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Live Logs' })).toBeVisible();
	await page.getByRole('link', { name: 'Settings' }).click();
	await expect(page.getByRole('heading', { name: 'Active Sessions' })).toBeVisible();
	await page.getByRole('link', { name: 'Home', exact: true }).first().click();
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
});
