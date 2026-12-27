// Signing in and out, each test in browsers of its own: the shared session stays signed in.
import { TEST_PASSWORD } from './data.ts';
import { expect, test, type Open } from './fixtures.ts';
import { startServer } from './server.ts';

test.use({ storageState: { cookies: [], origins: [] } });

/** A user agent per project, so a test finds its own session among those of the others. */
const agents: Record<string, string> = {
	chromium: 'Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0',
	webkit: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/140.0 OPR/120.0'
};

async function signedIn(open: Open, userAgent?: string) {
	const page = await open({ userAgent });
	await page.goto('/');
	await page.getByPlaceholder('Password').fill(TEST_PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	return page;
}

test('a wrong password is refused, the right one signs in', async ({ page }) => {
	await page.goto('/');
	await page.getByPlaceholder('Password').fill('wrong');
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByText('Wrong password.')).toBeVisible();
	await page.getByPlaceholder('Password').fill(TEST_PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await page.reload();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
});

test('the API asks to sign in first', async ({ request }) => {
	expect((await request.get('/api/units')).status()).toBe(401);
});

test('signing out shows the sign-in again', async ({ open }) => {
	const page = await signedIn(open);
	await page.goto('/settings/account');
	await page.getByRole('button', { name: 'Sign out', exact: true }).click();
	await expect(page.getByPlaceholder('Password')).toBeVisible();
	await page.reload();
	await expect(page.getByPlaceholder('Password')).toBeVisible();
});

test('a browser signed out from another goes back to the sign-in', async ({ open }, info) => {
	const agent = agents[info.project.name];
	test.skip(!agent, 'needs a user agent of its own');
	const away = await signedIn(open, agent);
	const here = await signedIn(open);
	await here.goto('/settings/account');
	const name = agent.includes('Firefox') ? 'Firefox on Linux' : 'Opera on Windows';
	await here.getByRole('button', { name: `Sign out ${name}` }).click();
	await expect(here.getByRole('cell', { name })).toHaveCount(0);
	// The page left open finds out on its next request.
	await away.reload();
	await expect(away.getByPlaceholder('Password')).toBeVisible();
});

test('a proxy in front signs in, and only it', async ({ open }, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'proxy', '-proxy-logout', '/']);
	const past = await open({ baseURL: server.origin });
	await past.goto('/');
	await expect(
		past.getByText("Not signed in: open Sysdeck through your proxy's address.")
	).toBeVisible();

	const through = await open({
		baseURL: server.origin,
		extraHTTPHeaders: { 'Remote-User': 'e2e' }
	});
	await through.goto('/settings/account');
	await expect(through.getByText('Signed in as e2e via proxy.')).toBeVisible();
	await expect(through.getByRole('button', { name: 'Sign out' })).toBeVisible();
	await expect(through.getByRole('heading', { name: 'Active sessions' })).toHaveCount(0);
	await through.goto('/settings/alerts');
	await expect(through.getByText('Update failed')).toBeVisible();
	await expect(through.getByText('New sign-in')).toHaveCount(0);
	await server.stop(past, through);
});
