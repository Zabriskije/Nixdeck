// The images: an update found, taken from a row or a container's page, and a clean up.
import { expect, row, test } from './fixtures.ts';
import { startServer } from './server.ts';

test('an update is taken, and goes, from a row and from a container’s page', async ({
	open
}, info) => {
	// An update and a clean up change what every test sees.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });

	await own.goto('/');
	const mark = row(own, 'grafana').getByRole('button', { name: 'Update', exact: true });
	await mark.click();
	await own.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click();
	await expect(mark).toHaveCount(0);

	// caddy's always fails in the demo: its button stays, drawn as failed, and a toast says why.
	await own.goto('/containers/caddy');
	const heading = own.getByRole('heading', { level: 1 });
	const caddy = heading.getByRole('button', { name: 'Update', exact: true });
	await caddy.click();
	await own.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click();
	await expect(caddy).toHaveClass(/failed/);
	// Pushover's toast comes too: the demo's never sends the alert of it.
	await expect(own.getByRole('alert').filter({ hasText: 'Could not update caddy' })).toBeVisible();

	// A group's row takes its containers' updates.
	await own.goto('/');
	await row(own, 'paperless').first().getByRole('button', { name: 'Update', exact: true }).click();
	await expect(own.getByRole('dialog')).toContainText('New version found: paperless-web 2.20.3.');
	await own.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click();
	const updates = own.getByRole('button', { name: 'Update', exact: true });
	await expect(updates).toHaveCount(1);

	// A check finds nothing new now but caddy's, which failed.
	const check = own.getByRole('button', { name: 'Check for updates' });
	await check.click();
	await expect(check).toBeEnabled();
	await expect(updates).toHaveCount(1);
	await server.stop(own);
});

test('a clean up deletes what it listed, and names what it could not', async ({ open }, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });

	await own.goto('/');
	const button = own.getByRole('button', { name: 'Clean up images' });
	await button.click();
	const dialog = own.getByRole('dialog', { name: 'Clean up images?' });
	await expect(dialog).toContainText('2 untagged images, freeing up to 749 MB');
	await dialog.getByRole('button', { name: 'Delete' }).click();
	await expect(dialog).toBeHidden();
	await expect(button).toBeEnabled();
	// The demo never removes postgres:15.
	await expect(own.getByRole('alert')).toContainText(
		'Could not remove postgres:15: read-only file system'
	);

	await button.click();
	await expect(dialog).toContainText('This deletes postgres:15, freeing up to');
	await server.stop(own);
});

test('a clean up takes the build cache once the settings say so', async ({ open }, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });

	await own.goto('/settings/images');
	const cache = own.getByRole('switch', { name: 'Delete the build cache when cleaning up' });
	const kept = own.waitForResponse((r) => r.url().endsWith('/api/updates/schedule') && r.ok());
	await cache.click();
	await kept;

	await own.goto('/');
	const button = own.getByRole('button', { name: 'Clean up images' });
	await button.click();
	const dialog = own.getByRole('dialog', { name: 'Clean up images?' });
	await expect(dialog).toContainText('and the build cache, freeing up to 1.90 GB');
	await dialog.getByRole('button', { name: 'Delete' }).click();
	await expect(dialog).toBeHidden();
	await expect(button).toBeEnabled();
	await button.click();
	await expect(dialog).toContainText('This deletes postgres:15, freeing up to');
	await server.stop(own);
});

test('a check that could not ask about an image is drawn as a warning, and says why', async ({
	open
}, info) => {
	// A check changes what every test sees.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });

	await own.goto('/');
	const check = own.getByRole('button', { name: 'Check for updates' });
	const color = (name: string) =>
		own.getByRole('button', { name }).evaluate((el) => getComputedStyle(el).color);
	const warn = await own.evaluate(() => {
		const probe = document.createElement('span');
		probe.style.color = 'var(--color-warn)';
		document.body.append(probe);
		const c = getComputedStyle(probe).color;
		probe.remove();
		return c;
	});
	// None before a check asked for.
	expect(await color('Check for updates')).not.toBe(warn);
	await check.click();
	await expect(
		own.getByRole('status').filter({ hasText: 'Could not check for updates' })
	).toContainText('the registry refused the login');
	expect(await color('Check for updates')).toBe(warn);
	expect(await color('Clean up images')).not.toBe(warn);
	await server.stop(own);
});
