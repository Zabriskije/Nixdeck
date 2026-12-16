// Editing a container's file: drafts, restoring, saving, checking and rebuilding.
import type { Page } from '@playwright/test';
import { expect, owned, test } from './fixtures.ts';
import { startServer } from './server.ts';

test.describe.configure({ mode: 'serial' });

const editor = (page: Page) => page.locator('.cm-content');

/** Opens the project's file and writes text at its end. */
async function append(page: Page, name: string, text: string) {
	await page.goto(`/containers/${name}/edit`);
	await expect(editor(page)).toContainText('virtualisation.oci-containers');
	await editor(page).click();
	await page.keyboard.press('ControlOrMeta+End');
	await page.keyboard.type(text);
}

test('changes stay as a draft, and restoring asks first', async ({ page }) => {
	await append(page, owned().edited, '\n# a draft');
	const save = page.getByRole('button', { name: 'Save', exact: true });
	await expect(save).toBeEnabled();
	await page.getByRole('link', { name: 'Home' }).first().click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await page.goto(`/containers/${owned().edited}/edit`);
	await expect(editor(page)).toContainText('# a draft');

	await page.getByRole('button', { name: 'Restore' }).click();
	const dialog = page.getByRole('dialog', { name: 'Restore the file?' });
	await expect(dialog).toBeVisible();
	await expect(dialog).toBeFocused();
	// A little above the middle of the window.
	const box = (await dialog.boundingBox())!;
	expect(box.y + box.height / 2).toBeLessThan(page.viewportSize()!.height / 2);
	await dialog.getByRole('button', { name: 'Restore' }).click();
	await expect(editor(page)).not.toContainText('# a draft');
	await expect(save).toBeDisabled();
});

test('a saved file is there after a reload', async ({ page }) => {
	await append(page, owned().edited, '\n# saved');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	await page.reload();
	await expect(editor(page)).toContainText('# saved');
});

test('a bracket without its pair keeps the file from being rebuilt', async ({ page }) => {
	await append(page, owned().edited, '\n{');
	await expect(page.getByRole('button', { name: 'Save and rebuild' })).toBeDisabled();
});

test('a rebuild shows its output and how it ended', async ({ open }, info) => {
	// The rebuild is the whole server's: on the shared one it would cover the others' editors.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	await append(own, 'caddy', '\n# rebuilt');
	await own.getByRole('button', { name: 'Save and rebuild' }).click();
	await expect(own.getByText('Rebuilding…', { exact: true }).first()).toBeVisible();
	await expect(own.getByText('Rebuilt', { exact: true }).first()).toBeVisible({ timeout: 20_000 });
	await own.getByRole('button', { name: 'Close' }).click();
	await expect(own.getByText('Rebuilt', { exact: true })).toHaveCount(0);
	server.stop();
});
