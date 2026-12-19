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

	await own.goto('/containers/caddy');
	const heading = own.getByRole('heading', { level: 1 });
	await heading.getByRole('button', { name: 'Update', exact: true }).click();
	await own.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click();
	await expect(heading.getByRole('button', { name: 'Update', exact: true })).toHaveCount(0);

	// A group's row takes its containers' updates.
	await own.goto('/');
	await row(own, 'paperless').first().getByRole('button', { name: 'Update', exact: true }).click();
	await expect(own.getByRole('dialog')).toContainText('New version found: paperless-web 2.20.3.');
	await own.getByRole('dialog').getByRole('button', { name: 'Update', exact: true }).click();
	await expect(own.getByRole('button', { name: 'Update', exact: true })).toHaveCount(0);

	// A check finds nothing new now.
	const check = own.getByRole('button', { name: 'Check for updates' });
	await check.click();
	await expect(check).toBeEnabled();
	await expect(own.getByRole('button', { name: 'Update', exact: true })).toHaveCount(0);
	await server.stop(own);
});

test('a clean up deletes what it listed, and then finds nothing', async ({ open }, info) => {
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

	await button.click();
	await expect(dialog).toContainText('Nothing to clean up: every image is in use.');
	await expect(dialog.getByRole('button', { name: 'Delete' })).toBeDisabled();
	await server.stop(own);
});
