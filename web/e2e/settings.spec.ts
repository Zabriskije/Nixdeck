// The settings' file, changed by hand while the app runs: on a server of each test's own, as it
// holds for all of it.
import fs from 'node:fs';
import path from 'node:path';
import { expect, row, test } from './fixtures.ts';
import { TEST_DIR, TEST_PASSWORD } from './data.ts';
import { startServer } from './server.ts';

test('a change by hand to settings.yaml applies at once, and one not valid says so and locks the settings', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const file = path.join(server.dir, 'settings.yaml');
	const page = await open({ baseURL: server.origin });
	await page.goto('/settings/images');
	const update = page.getByRole('switch', { name: 'Update containers' });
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

test('the channels of settings.yaml are by name, a secret’s field locked, and says when the secret does not read', async ({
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
	await expect(page.getByRole('row').nth(2)).toContainText('Zed');
	await expect(page.getByRole('row').nth(1)).toContainText('Any');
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
	await expect(page.getByRole('row').nth(2)).toContainText('2');
	expect(fs.readFileSync(path.join(server.dir, 'settings.yaml'), 'utf8')).toContain(secret);
	await server.stop(page);
});

test('settings the configuration sets show locked, and say where they are set', async ({
	open
}, info) => {
	const nix = info.outputPath('settings.json');
	fs.writeFileSync(
		nix,
		JSON.stringify({
			sessions: { timeout: '1d' },
			containers: { links: { caddy: { url: 'https://example.com' } } },
			images: { update: { on: true } },
			alerts: { channels: { Phone: { service: 'ntfy', server: 'ntfy.sh', topic: 'abc' } } }
		})
	);
	const server = await startServer(info.parallelIndex, [
		'-settings',
		nix,
		'-password-file',
		path.join(TEST_DIR, 'declared')
	]);
	const page = await open({ baseURL: server.origin, storageState: { cookies: [], origins: [] } });
	await page.goto('/');
	await page.getByPlaceholder('Password').fill(TEST_PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(row(page, 'caddy').getByRole('button', { name: 'Turn off alerts' })).toBeDisabled();

	const managed = page.getByText('Managed in services.nixdeck.settings', { exact: true });
	await page.goto('/settings/account');
	await expect(
		page.getByText('The password is set in services.nixdeck.passwordHashFile.')
	).toBeVisible();
	await expect(managed).toHaveCount(1);
	const timeout = page.getByRole('button', { name: 'Require password' });
	await expect(timeout).toContainText('After 1 day of inactivity');
	await expect(timeout).toBeDisabled();

	await page.goto('/settings/links');
	await expect(page.getByLabel('Address for caddy')).toHaveValue('https://example.com');
	await expect(page.getByLabel('Address for caddy')).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Add link' })).toBeDisabled();

	await page.goto('/settings/images');
	const update = page.getByRole('switch', { name: 'Update containers' });
	await expect(update).toBeChecked();
	await expect(update).toBeDisabled();

	await page.goto('/settings/alerts');
	await expect(page.getByRole('button', { name: 'Add channel' })).toBeDisabled();
	await expect(page.getByRole('switch', { name: 'Container failed' })).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Test Phone' })).toBeEnabled();
	await expect(page.getByRole('button', { name: 'Open menu for Phone' })).toBeDisabled();

	// At the end of the title's line, and under it when there is no room.
	const title = page.getByRole('heading', { name: 'Alerts', exact: true });
	await expect(managed).toHaveCount(1);
	for (const [width, beside] of [
		[1300, true],
		[320, false]
	] as const) {
		await page.setViewportSize({ width, height: 800 });
		const [t, m] = [(await title.boundingBox())!, (await managed.boundingBox())!];
		if (beside) expect(m.y, `at ${width}px`).toBeLessThan(t.y + t.height);
		else expect(m.y, `at ${width}px`).toBeGreaterThanOrEqual(t.y + t.height);
	}

	// What is off is dimmed, its name too, and under the plain arrow.
	await page.setViewportSize({ width: 1300, height: 800 });
	for (const where of [
		'/',
		'/settings/account',
		'/settings/links',
		'/settings/images',
		'/settings/alerts'
	]) {
		await page.goto(where);
		await expect(page.locator(':disabled:visible').first()).toBeVisible();
		const wrong = await page.locator(':disabled:visible').evaluateAll((all) =>
			all.flatMap((e) => {
				e.scrollIntoView({ block: 'center' });
				const r = e.getBoundingClientRect();
				const under = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)!;
				const names = [...((e as HTMLInputElement).labels ?? [])].filter(
					(l) => !l.classList.contains('sr-only')
				);
				const bright = [e, ...names].filter((x) => getComputedStyle(x).opacity === '1');
				const cursor = getComputedStyle(under).cursor;
				return cursor === 'default' && !bright.length
					? []
					: [`${e.outerHTML.slice(0, 120)}: ${cursor}, ${bright.length} bright`];
			})
		);
		expect(wrong, where).toEqual([]);
	}

	// It moves neither the title nor, beside it, the line below: they are where Account has them, whose
	// title has nothing beside it.
	const measure = () =>
		page.evaluate(() => {
			const card = document.querySelector('.card:has(> .card-head)')!;
			const at = (e: Element) => e.getBoundingClientRect().top - card.getBoundingClientRect().top;
			const title = card.querySelector('h2')!;
			const note = card.querySelector('.card-head .locked');
			return {
				title: at(title).toFixed(2),
				line: at(card.querySelector('hr')!).toFixed(2),
				below: !!note && at(note) > at(title) + title.getBoundingClientRect().height
			};
		});
	await page.goto('/settings/account');
	await expect(managed).toBeVisible();
	const plain = await measure();
	for (const section of ['images', 'alerts', 'links']) {
		await page.goto(`/settings/${section}`);
		await expect(managed).toBeVisible();
		for (let width = 1300; width >= 320; width -= 20) {
			await page.setViewportSize({ width, height: 800 });
			const now = await measure();
			expect(now.title, `${section}'s title at ${width}px`).toBe(plain.title);
			if (!now.below) expect(now.line, `${section}'s line at ${width}px`).toBe(plain.line);
		}
		await page.setViewportSize({ width: 1300, height: 800 });
	}

	expect(fs.existsSync(path.join(server.dir, 'settings.yaml'))).toBe(false);
	await server.stop(page);
});
