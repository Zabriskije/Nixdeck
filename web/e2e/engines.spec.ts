// Docker or Podman not answering: the notice that says so, and no bars while it lasts.
import { expect, row, test } from './fixtures.ts';
import { startServer } from './server.ts';

test('an engine not answering is said on the home and its containers’ pages, and leaves no bars', async ({
	open
}, info) => {
	// The engine is the whole server's: on the shared one the others' bars would go too.
	const server = await startServer(info.parallelIndex, [
		'-auth',
		'none',
		'-demo-engine',
		'stopped'
	]);
	const own = await open({ baseURL: server.origin });
	const said = "Docker is not running, so the containers' usage is missing.";

	await own.goto('/');
	await expect(own.locator('.info-card .notice')).toHaveText(said);
	// Running, stopped, failed, a group, Disabled: no row has a bar.
	await expect(row(own, 'caddy')).toBeVisible();
	await expect(row(own, 'jellyfin')).toBeVisible();
	await expect(own.locator('.containers-table .meter')).toHaveCount(0);

	await own.goto('/containers/caddy');
	await expect(own.locator('.info-card .notice')).toHaveText(said);
	await server.stop(own);
});
