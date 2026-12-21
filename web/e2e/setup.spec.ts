// A password chosen in the browser, on a server of the test's own that has none yet: choosing it
// with the code from the log, then changing it.
import { expect, test } from './fixtures.ts';
import { startServer, type Server } from './server.ts';

test.use({ storageState: { cookies: [], origins: [] } });

let server: Server;
let code: string;
let origin: string;

test.beforeAll(async () => {
	server = await startServer(test.info().parallelIndex);
	origin = server.origin;
	code = await server.logged(/enter code (\S+)/);
});

test.afterAll(() => server.stop());

test.describe.configure({ mode: 'serial' });

test('the first password is chosen with the code from the log', async ({ page }) => {
	await page.goto(origin);
	await page.getByPlaceholder('Code').fill('nope');
	await page.getByPlaceholder('New password').fill('first-password-1');
	await page.getByPlaceholder('Confirm password').fill('first-password-1');
	await page.getByRole('button', { name: 'Set password' }).click();
	await expect(page.getByText('Wrong code.')).toBeVisible();
	await page.getByPlaceholder('Code').fill(code);
	await page.getByRole('button', { name: 'Set password' }).click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
});

test('changing it signs in with the new one only', async ({ page, open }) => {
	await page.goto(origin);
	await page.getByPlaceholder('Password').fill('first-password-1');
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await page.goto(`${origin}/settings/account`);
	await page.getByPlaceholder('Current password').fill('first-password-1');
	await page.getByPlaceholder('New password').fill('second-password-2');
	await page.getByPlaceholder('Confirm password').fill('second-password-2');
	await page.getByRole('button', { name: 'Change password' }).click();
	await expect(page.getByText('Password changed.')).toBeVisible();

	const other = await open();
	await other.goto(origin);
	await other.getByPlaceholder('Password').fill('first-password-1');
	await other.getByRole('button', { name: 'Sign in' }).click();
	await expect(other.getByText('Wrong password.')).toBeVisible();
	await other.getByPlaceholder('Password').fill('second-password-2');
	await other.getByRole('button', { name: 'Sign in' }).click();
	await expect(other.getByRole('heading', { name: 'Containers' })).toBeVisible();
});

test('another browser’s sign-in shows in the signed-in ones, not in its own', async ({
	page,
	open
}) => {
	await page.goto(origin);
	await page.getByPlaceholder('Password').fill('second-password-2');
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();

	const other = await open();
	await other.goto(origin);
	await other.getByPlaceholder('Password').fill('second-password-2');
	await other.getByRole('button', { name: 'Sign in' }).click();
	await expect(other.getByRole('heading', { name: 'Containers' })).toBeVisible();

	const toast = page.getByRole('status').filter({ hasText: /New sign-in from/ });
	await expect(toast).toBeVisible();
	await toast.getByRole('link', { name: 'Sessions' }).click();
	await expect(page).toHaveURL(/\/settings\/account$/);
	await expect(toast).toBeHidden();
	await expect(other.getByText(/New sign-in from/)).toBeHidden();
});
