// The Stack Editor: drafts of texts and states, discarding them, checking and rebuilding.
import type { Page } from '@playwright/test';
import { expect, owned, row, test } from './fixtures.ts';
import { startServer } from './server.ts';

test.describe.configure({ mode: 'serial' });

const editor = (page: Page) => page.locator('.cm-content');
const rebuild = (page: Page) => page.getByRole('button', { name: 'Rebuild', exact: true });
/** Waits for the rebuild started to end well: the demo's takes a few seconds. */
const rebuilt = (page: Page) =>
	expect(page.getByText('Rebuilt', { exact: true }).first()).toBeVisible({ timeout: 20_000 });
/** A file's link in the list, marked with a change not applied yet. */
const marked = (page: Page, name: string, what = 'Changed') =>
	page
		.getByRole('navigation', { name: 'Files' })
		.getByRole('link', { name: new RegExp(`^${name}\\b.*${what}, not applied yet`) });
const changed = (page: Page, name: string) => marked(page, name);

/** Opens a file of the folder and writes text at its end. */
async function append(page: Page, name: string, text: string) {
	await page.goto(`/stacks?file=${name}.nix`);
	await expect(editor(page)).toContainText('virtualisation.oci-containers');
	await editor(page).click();
	await page.keyboard.press('ControlOrMeta+End');
	await page.keyboard.type(text);
}

/** Picks a state for the file shown. */
async function pickState(page: Page, state: string) {
	await page.getByRole('button', { name: 'State' }).click();
	await page.getByRole('option', { name: state }).click();
}

test('changes stay as a draft, and discarding them asks first', async ({ page }) => {
	const name = owned().edited;
	await append(page, name, '\n# a draft');
	await pickState(page, 'Manual');
	await expect(changed(page, name)).toBeVisible();
	await page.getByRole('link', { name: 'Home', exact: true }).first().click();
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await page.goto(`/stacks?file=${name}.nix`);
	await expect(editor(page)).toContainText('# a draft');
	await expect(page.getByRole('button', { name: 'State' })).toHaveText('Manual');

	await page.getByRole('button', { name: 'Discard the changes' }).click();
	const dialog = page.getByRole('dialog', { name: 'Discard the changes?' });
	await expect(dialog).toBeVisible();
	await expect(dialog).toBeFocused();
	// A little above the middle of the window.
	const box = (await dialog.boundingBox())!;
	expect(box.y + box.height / 2).toBeLessThan(page.viewportSize()!.height / 2);
	await dialog.getByRole('button', { name: 'Discard' }).click();
	await expect(editor(page)).not.toContainText('# a draft');
	await expect(page.getByRole('button', { name: 'State' })).toHaveText('Autostart');
	await expect(changed(page, name)).toHaveCount(0);
});

test('a bracket without its pair keeps the rebuild off', async ({ page }) => {
	await append(page, owned().edited, '\n{');
	await expect(rebuild(page)).toBeDisabled();
});

test('a Compose file or a docker run becomes Nix, one step to undo, or says why it cannot', async ({
	page
}) => {
	const name = owned().edited;
	await page.goto(`/stacks?file=${name}.nix`);
	await expect(editor(page)).toContainText('virtualisation.oci-containers');
	const convert = page.getByRole('button', { name: 'Convert to Nix' });
	await expect(convert).toHaveCount(0);

	await editor(page).click();
	await page.keyboard.press('ControlOrMeta+A');
	await page.keyboard.insertText(
		'services:\n  web:\n    image: nginx\n    volumes: [./html:/usr/share/nginx/html]\n'
	);
	await convert.click();
	await expect(editor(page)).toContainText(`containers.${name} = {`);
	await expect(editor(page)).toContainText(`/srv/${name}/html:/usr/share/nginx/html`);
	await expect(convert).toHaveCount(0);
	await editor(page).click();
	await page.keyboard.press('ControlOrMeta+Z');
	await expect(editor(page)).toContainText('image: nginx');

	await page.keyboard.press('ControlOrMeta+A');
	await page.keyboard.insertText('services:\n  web:\n    build: .\n');
	await convert.click();
	await expect(page.getByText('Could not convert: not supported: build in web')).toBeVisible();
	await expect(editor(page)).toContainText('build: .');

	await editor(page).click();
	await page.keyboard.press('ControlOrMeta+A');
	await page.keyboard.insertText('docker run -d -v ./html:/html nginx');
	await convert.click();
	await expect(editor(page)).toContainText(`/srv/${name}/html:/html`);
});

test('Edit opens the container’s file', async ({ page }) => {
	await page.goto('/');
	const caddy = row(page, 'caddy');
	await caddy.getByRole('link', { name: 'Edit', exact: true }).click();
	await expect(page).toHaveURL(/\/stacks\?file=caddy\.nix$/);
	await expect(page.getByRole('heading', { name: 'caddy', level: 2 })).toBeVisible();
});

test('a rebuild writes the changes, then shows its output and how it ended', async ({
	open
}, info) => {
	// The rebuild is the whole server's: on the shared one it would cover the others' editors.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	await append(own, 'caddy', '\n# rebuilt');
	await pickState(own, 'Manual');
	await rebuild(own).click();
	await expect(own.getByText('Rebuilding…', { exact: true }).first()).toBeVisible();
	await rebuilt(own);
	// Scrolled past its state, the pill that keeps it in view is as tall as any other pill.
	await own.locator('.rebuild-lines').evaluate((box) => box.scrollTo(0, box.scrollHeight));
	const pill = own.locator('.log-pill');
	await expect(pill).toBeVisible();
	const tall = await pill.evaluate((p) => {
		const probe = document.createElement('span');
		probe.className = 'pill pill-text';
		probe.style.display = 'inline-flex';
		probe.textContent = 'Today';
		document.body.append(probe);
		const own = probe.getBoundingClientRect().height;
		probe.remove();
		return { pill: p.getBoundingClientRect().height, own };
	});
	expect(tall.pill).toBeCloseTo(tall.own, 1);
	await own.getByRole('main').getByRole('button', { name: 'Close' }).click();
	await expect(own.getByText('Rebuilt', { exact: true })).toHaveCount(0);
	await expect(changed(own, 'caddy')).toHaveCount(0);

	await own.reload();
	await expect(editor(own)).toContainText('# rebuilt');
	const heading = own.getByRole('heading', { name: 'caddy', level: 2 });
	await expect(heading.getByRole('img', { name: 'Manual', exact: true })).toBeVisible();
	await own.goto('/');
	await expect(row(own, 'caddy').getByRole('img', { name: 'Manual', exact: true })).toBeVisible();
	await server.stop(own);
});

test('a failed rebuild’s output is there again on opening, and from the title card', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	// The page keeps such a file from being rebuilt: only another way can.
	await own.request.post('/api/rebuild', { data: { files: { 'caddy.nix': '{\n' } } });
	await expect
		.poll(async () => (await own.request.get('/api/rebuild')).text(), { timeout: 20_000 })
		.toContain('"state":"failed"');
	await own.goto('/stacks');
	const output = own.locator('.rebuild').getByText('error:', { exact: false }).first();
	await expect(output).toBeVisible();
	await own.getByRole('button', { name: 'Close' }).click();
	await expect(output).toBeHidden();
	await own.getByRole('button', { name: 'Last rebuild failed' }).click();
	await expect(output).toBeVisible();
	await server.stop(own);
});

test('a file whose state the app may not change says why', async ({ page }) => {
	await page.goto('/stacks?file=ntfy.nix');
	await expect(
		page.getByRole('paragraph').getByText("Sysdeck can't tell which containers it declares")
	).toBeVisible();
	await expect(page.getByRole('button', { name: 'State' })).toBeDisabled();
});

test('Disabled on a file others need says so, and keeps from rebuilding', async ({ page }) => {
	await page.goto('/stacks?file=caddy.nix');
	await expect(editor(page)).toContainText('virtualisation.oci-containers');
	await expect(rebuild(page)).toBeEnabled();
	await pickState(page, 'Disabled');
	await expect(
		page.getByRole('paragraph').getByText('Disabled would break the rebuild')
	).toBeVisible();
	await expect(rebuild(page)).toBeDisabled();
});

test('deleting a file asks first, waits for the rebuild, and keeps it if others need it', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	const files = own.getByRole('navigation', { name: 'Files' });
	await own.goto('/stacks?file=caddy.nix');
	await own.getByRole('button', { name: 'Delete the file' }).click();
	await own
		.getByRole('dialog', { name: 'Delete caddy?' })
		.getByRole('button', { name: 'Delete' })
		.click();
	await expect(
		own.getByRole('paragraph').getByText('deleting it would break the rebuild')
	).toBeVisible();
	await expect(rebuild(own)).toBeDisabled();
	await own.getByRole('button', { name: 'Discard the changes' }).click();
	await own
		.getByRole('dialog', { name: 'Discard the changes?' })
		.getByRole('button', { name: 'Discard' })
		.click();

	await own.goto('/stacks?file=glance.nix');
	await expect(editor(own)).toContainText('virtualisation.oci-containers');
	await own.getByRole('button', { name: 'Delete the file' }).click();
	const dialog = own.getByRole('dialog', { name: 'Delete glance?' });
	await expect(dialog).toContainText('with it glance');
	await dialog.getByRole('button', { name: 'Delete' }).click();
	await expect(marked(own, 'glance', 'Deleted')).toBeVisible();
	await expect(editor(own)).toHaveAttribute('aria-readonly', 'true');
	await expect(own.getByRole('button', { name: 'State' })).toBeDisabled();

	await rebuild(own).click();
	await expect(files.getByRole('link', { name: 'glance' })).toHaveCount(0);
	await expect(own).not.toHaveURL(/glance/);
	await expect(editor(own)).toContainText('virtualisation.oci-containers');
	await expect(own.getByText('Could not read')).toHaveCount(0);
	await server.stop(own);
});

test('a new file asks its name, waits for the rebuild, and may be discarded before', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	const files = own.getByRole('navigation', { name: 'Files' });
	await own.goto('/stacks');
	const name = async (text: string) => {
		await own.getByRole('button', { name: 'New file' }).click();
		const dialog = own.getByRole('dialog', { name: 'New file' });
		await dialog.getByRole('textbox', { name: 'Name' }).fill(text);
		return dialog;
	};
	let dialog = await name('caddy');
	await expect(dialog).toContainText('caddy.nix is in the folder already.');
	await expect(dialog.getByRole('button', { name: 'Create' })).toBeDisabled();
	await dialog.getByRole('textbox', { name: 'Name' }).fill('1app');
	await expect(dialog).toContainText('A letter, then letters, digits');
	await dialog.getByRole('textbox', { name: 'Name' }).fill('my-app');
	await dialog.getByRole('textbox', { name: 'Name' }).press('Enter');
	await expect(own).toHaveURL(/file=my-app\.nix/);
	await expect(editor(own)).toContainText('containers.my-app');
	await expect(own.getByRole('button', { name: 'Delete the file' })).toBeDisabled();
	await expect(own.getByRole('button', { name: 'State' })).toBeDisabled();

	// Discarded before the rebuild, it was never there.
	await own.getByRole('button', { name: 'Discard the changes' }).click();
	await own
		.getByRole('dialog', { name: 'Discard my-app?' })
		.getByRole('button', { name: 'Discard' })
		.click();
	await expect(files.getByRole('link', { name: 'my-app' })).toHaveCount(0);
	await expect(own).not.toHaveURL(/my-app/);

	dialog = await name('my-app');
	await dialog.getByRole('button', { name: 'Create' }).click();
	await rebuild(own).click();
	await expect(marked(own, 'my-app', 'New')).toHaveCount(0);
	// Reloaded while it runs, the page would cut its stream of the rebuild.
	await rebuilt(own);
	await own.reload();
	await expect(editor(own)).toContainText('containers.my-app');
	await server.stop(own);
});

test('a file that sets autoStart itself may only be Disabled, and says why', async ({ page }) => {
	await page.goto('/stacks?file=vaultwarden.nix');
	await expect(
		page.getByRole('paragraph').getByText('so the file decides whether it starts at boot')
	).toBeVisible();
	const heading = page.getByRole('heading', { name: 'vaultwarden', level: 2 });
	await expect(heading.getByRole('img', { name: 'Manual', exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'State' }).click();
	await expect(page.getByRole('option', { name: 'Autostart' })).toBeDisabled();
	await expect(page.getByRole('option', { name: 'Manual' })).toBeDisabled();
	await expect(page.getByRole('option', { name: 'Disabled' })).toBeEnabled();
});
