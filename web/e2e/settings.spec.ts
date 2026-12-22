// The settings' file, changed by hand while the app runs: on a server of each test's own, as it
// holds for all of it.
import fs from 'node:fs';
import path from 'node:path';
import { expect, test } from './fixtures.ts';
import { startServer } from './server.ts';

test('a change by hand to settings.yaml applies at once, and one not valid says so and locks the settings', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const file = path.join(server.dir, 'settings.yaml');
	const page = await open({ baseURL: server.origin });
	await page.goto('/settings/images');
	const update = page.getByRole('switch', { name: 'Update automatically' });
	await expect(update).not.toBeChecked();

	fs.writeFileSync(file, '# mine\nimages:\n  update: { on: true }\n');
	await expect(update).toBeChecked();

	fs.writeFileSync(file, 'images:\n  onn: true\n');
	const toast = page.getByRole('alert').filter({ hasText: 'settings.yaml' });
	await expect(toast).toContainText('line 2: unknown setting images.onn');
	await expect(update).toBeDisabled();
	// The last valid ones hold.
	await expect(update).toBeChecked();

	// Closed, it is back on a page it is about, and on no other.
	const section = (name: string) =>
		page.getByRole('navigation', { name: 'Settings' }).getByRole('link', { name });
	await toast.getByRole('button', { name: 'Close' }).click();
	await expect(toast).toBeHidden();
	await section('Account').click();
	await expect(page.getByRole('heading', { name: 'Account' }).first()).toBeVisible();
	await expect(toast).toBeHidden();
	await section('Alerts').click();
	await expect(toast).toBeVisible();
	await expect(page.getByRole('button', { name: 'Add channel' })).toBeDisabled();
	await expect(page.getByRole('switch', { name: 'Container failed' })).toBeDisabled();

	fs.writeFileSync(file, 'images:\n  removeReplaced: false\n');
	await expect(toast).toBeHidden();
	await expect(page.getByRole('button', { name: 'Add channel' })).toBeEnabled();
	await server.stop(page);
});

test('a channel of settings.yaml is in its order, its secret’s field locked, and says when the secret does not read', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const secret = path.join(server.dir, 'theirs');
	const page = await open({ baseURL: server.origin });
	await page.goto('/settings/alerts');
	await expect(page.getByRole('cell', { name: 'Telegram' }).first()).toBeVisible();
	fs.writeFileSync(
		path.join(server.dir, 'settings.yaml'),
		`alerts:
  channels:
    Zed: { service: telegram, chats: 1, tokenFile: ${secret} }
    Any: { service: ntfy, server: ntfy.sh, topic: abc }
`
	);
	await expect(page.getByRole('row').nth(1)).toContainText('Zed');
	await expect(page.getByRole('row').nth(2)).toContainText('Any');
	const toast = page.getByRole('alert').filter({ hasText: 'Zed cannot send alerts' });
	await expect(toast).toContainText('could not read its tokenFile: no such file or directory');
	fs.writeFileSync(secret, '123:abc');
	await expect(toast).toBeHidden();

	await page.getByRole('button', { name: 'Open menu for Zed' }).click();
	await page.getByRole('button', { name: 'Edit' }).click();
	const token = page.getByRole('dialog').getByLabel('Bot token');
	await expect(token).toBeDisabled();
	await expect(token).toHaveValue('Set in settings.yaml');
	await page.getByRole('dialog').getByLabel('Chats').fill('2');
	await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByRole('row').nth(1)).toContainText('2');
	expect(fs.readFileSync(path.join(server.dir, 'settings.yaml'), 'utf8')).toContain(secret);
	await server.stop(page);
});
