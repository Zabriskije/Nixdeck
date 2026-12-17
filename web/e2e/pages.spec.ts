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
	await page.getByRole('link', { name: 'Home' }).first().click();
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
});
