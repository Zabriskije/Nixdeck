// Every page opens and shows what it is for, without an error.
import type { Page } from '@playwright/test';
import { expect, row, test } from './fixtures.ts';
import { startServer } from './server.ts';

test('home', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	await expect(page.locator('svg path.line').first()).toBeVisible();
});

test('the icons and the manifest are files of the app', async ({ page, request }) => {
	await page.goto('/');
	const links = await page
		.locator('link[rel="icon"], link[rel="apple-touch-icon"]')
		.evaluateAll((all) => all.map((l) => l.getAttribute('href')!));
	const manifest = await (await request.get('/manifest.json')).json();
	const icons = [...links, ...manifest.icons.map((i: { src: string }) => i.src)];
	expect(icons).toHaveLength(6);
	// A file that is not there answers the page instead.
	for (const icon of icons) {
		expect((await request.get(icon)).headers()['content-type'], icon).toMatch(/^image\//);
	}
});

test('a container', async ({ page }) => {
	await page.goto('/containers/caddy');
	await expect(page.getByRole('heading', { name: 'caddy' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Live logs' })).toBeVisible();
	await expect(page.locator('.line').first()).toBeVisible();
});

test('a container that is not there', async ({ page }) => {
	await page.goto('/containers/nope');
	await expect(page.getByText('No container named “nope”.')).toBeVisible();
});

test('the stack editor', async ({ page }) => {
	await page.goto('/stacks');
	await expect(page.getByRole('heading', { name: 'Stack editor' })).toBeVisible();
	await expect(page.locator('.cm-content')).toContainText('virtualisation.oci-containers');
	await expect(page.getByRole('button', { name: 'Rebuild', exact: true })).toBeEnabled();
});

test('a file Disabled stays in the list, and opens in the stack editor', async ({ page }) => {
	await page.goto('/');
	const homepage = row(page, 'homepage');
	await expect(homepage.getByRole('img', { name: 'Disabled', exact: true })).toBeVisible();
	await homepage.getByRole('link', { name: 'homepage', exact: true }).click();
	await expect(page).toHaveURL(/\/stacks\?file=homepage\.nix$/);
	await expect(page.locator('.cm-content')).toContainText('homepage-web');
});

test('a container not managed, or in a file to fix, says so after its name', async ({ page }) => {
	await page.goto('/');
	await expect(row(page, 'jellyfin').getByRole('img', { name: 'Not managed' })).toBeVisible();
	await expect(row(page, 'ntfy').getByRole('img', { name: 'Notice' })).toBeVisible();
	await expect(row(page, 'caddy').getByRole('img', { name: /Notice|Not managed/ })).toHaveCount(0);
});

// A group as a user writes one, named as one of its containers, and also as compose2nix writes one.
const groups = [
	{
		name: 'gitea',
		target: 'gitea.target',
		path: 'gitea.target',
		containers: ['gitea', 'gitea-db']
	},
	{
		name: 'paperless',
		path: 'paperless',
		target: 'docker-compose-paperless-root.target',
		containers: ['paperless-db', 'paperless-web']
	}
];

for (const g of groups) {
	test(`a group is one row, which opens its containers under it: ${g.name}`, async ({ page }) => {
		await page.goto('/');
		await expect(row(page, g.containers[1])).toHaveCount(0);
		await page.getByRole('button', { name: `Show ${g.name}’s containers` }).click();
		// The group's row is first: a container may have its name.
		for (const c of g.containers) await expect(row(page, c).last()).toBeVisible();
		await page.getByRole('button', { name: `Hide ${g.name}’s containers` }).click();
		await expect(row(page, g.containers[1])).toHaveCount(0);
	});

	test(`a group’s page, with its containers’ logs together: ${g.name}`, async ({ page }) => {
		await page.goto(`/containers/${g.path}`);
		await expect(page.getByRole('heading', { name: g.name })).toBeVisible();
		for (const c of g.containers)
			await expect(
				page.locator('.line .from', { hasText: new RegExp(`^${c}$`) }).first()
			).toBeVisible();
	});
}

test('a container’s ports open its address, past two the rest in a menu', async ({ page }) => {
	await page.goto('/');
	const port = (scope: typeof page | ReturnType<typeof row>, n: number) =>
		scope.getByRole('link', { name: String(n), exact: true });
	await expect(port(row(page, 'vaultwarden'), 8222)).toHaveAttribute(
		'href',
		'http://127.0.0.1:8222'
	);
	await expect(port(row(page, 'vaultwarden'), 8222)).toHaveAttribute('target', '_blank');
	const gitea = row(page, 'gitea').first();
	await expect(port(gitea, 22)).toBeVisible();
	await expect(port(gitea, 3000)).toBeVisible();
	const paperless = row(page, 'paperless');
	await expect(port(paperless, 5432)).toBeVisible();
	await expect(port(paperless, 6379)).toHaveCount(0);
	await paperless.getByRole('button', { name: 'More ports' }).click();
	await expect(page.getByRole('link', { name: '6379' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:6379'
	);
	await expect(page.getByRole('link', { name: '8000' })).toBeVisible();
});

test('a container’s card says its ports, networks and uptime', async ({ page }) => {
	await page.goto('/containers/paperless');
	const facts = page.locator('.info-card .row');
	await expect(facts.getByRole('img', { name: 'Ports' })).toBeVisible();
	for (const n of [5432, 6379, 8000])
		await expect(facts.getByRole('link', { name: String(n), exact: true })).toBeVisible();
	await expect(facts.getByRole('button', { name: 'More ports' })).toHaveCount(0);
	await expect(facts.getByText('paperless, proxy', { exact: true })).toBeVisible();
	await expect(facts.getByText(/^\d+ (minute|hour|day)s?$/)).toBeVisible();
	await expect(facts.getByText('.service')).toHaveCount(0);
});

test('a file’s card in the stack editor names its service', async ({ page }) => {
	await page.goto('/stacks?file=vaultwarden.nix');
	await expect(page.getByText('docker-vaultwarden.service', { exact: true })).toBeVisible();
});

for (const g of groups) {
	test(`a group’s card in the stack editor names its target: ${g.name}`, async ({ page }) => {
		await page.goto(`/stacks?file=${g.name}.nix`);
		await expect(page.getByText(g.target, { exact: true })).toBeVisible();
	});
}

test('a chart’s tip lists a group as one, without its containers', async ({ page, hasTouch }) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/');
	const chart = page.locator('.chart').first();
	await expect(chart.locator('path.line').first()).toBeVisible();
	const box = (await chart.boundingBox())!;
	await page.mouse.move(box.x + box.width - 1, box.y + box.height / 2);
	const labels = page.locator('.tip:popover-open .parts .label:not(.value)');
	await expect(labels.first()).toBeVisible();
	const names = await labels.allTextContents();
	for (const g of groups) {
		expect(names.filter((n) => n === g.name)).toHaveLength(1);
		for (const c of g.containers.filter((c) => c !== g.name)) expect(names).not.toContain(c);
	}
});

test('the settings', async ({ page }) => {
	await page.goto('/settings');
	await expect(page).toHaveURL(/\/settings\/account$/);
	await expect(page.getByRole('heading', { name: 'Active sessions' })).toBeVisible();
	await expect(page.getByText('This browser')).toBeVisible();
});

test('the version, the source and the licenses', async ({ page }) => {
	await page.goto('/settings/about');
	await expect(page.getByText(/^Version \d+\.\d+\.\d+/)).toBeVisible();
	await expect(page.getByRole('link', { name: 'Source code' })).toBeVisible();
	const href = await page.getByRole('link', { name: 'Open source licenses' }).getAttribute('href');
	const licenses = await page.request.get(href!);
	expect(licenses.headers()['content-type']).toContain('text/plain');
	expect(await licenses.text()).toMatch(/^svelte \d/m);
});

test('a container’s alerts go off and on, and a group’s with its containers', async ({
	open
}, info) => {
	// What it turns off lasts for the whole server.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	await own.setViewportSize({ width: 1300, height: 800 });
	await own.goto('/');
	const caddy = row(own, 'caddy');
	await caddy.getByRole('button', { name: 'Turn off alerts' }).click();
	await expect(caddy.getByRole('button', { name: 'Turn on alerts' })).toBeVisible();
	await own.reload();
	await expect(caddy.getByRole('button', { name: 'Turn on alerts' })).toBeVisible();

	const group = row(own, 'gitea').first();
	await group.getByRole('button', { name: 'Turn off alerts' }).click();
	await expect(group.getByRole('button', { name: 'Turn on alerts' })).toBeVisible();
	await own.getByRole('button', { name: 'Show gitea’s containers' }).click();
	const db = row(own, 'gitea-db');
	await db.getByRole('button', { name: 'Turn on alerts' }).click();
	// One of its containers alerts again: the group's turns them all off.
	await expect(db.getByRole('button', { name: 'Turn off alerts' })).toBeVisible();
	await expect(group.getByRole('button', { name: 'Turn off alerts' })).toBeVisible();
	await server.stop(own);
});

test('the updates’ schedule is chosen, and kept', async ({ open }, info) => {
	// What it chooses lasts for the whole server.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	await own.goto('/settings/images');
	const replaced = own.getByRole('switch', { name: 'Delete old images after updating' });
	const cache = own.getByRole('switch', { name: 'Delete the build cache when cleaning up' });
	const update = own.getByRole('switch', { name: 'Update containers' });
	const prune = own.getByRole('switch', { name: 'Delete unused images' });
	const [updateAt, pruneAt] = [0, 1].map((i) => own.getByLabel('Time', { exact: true }).nth(i));
	await expect(replaced).toBeChecked();
	await expect(cache).not.toBeChecked();
	await expect(update).not.toBeChecked();
	await expect(updateAt).toBeDisabled();
	await expect(pruneAt).toBeDisabled();

	await replaced.click();
	await cache.click();
	await update.click();
	await updateAt.fill('03:30');
	await updateAt.blur();
	// What is not a time goes back; the steps are half hours, around midnight too.
	await updateAt.fill('25:00');
	await updateAt.blur();
	await expect(updateAt).toHaveValue('03:30');
	await updateAt.fill('2350');
	await updateAt.press('ArrowUp');
	await expect(updateAt).toHaveValue('00:00');
	await own.getByRole('button', { name: 'Decrease' }).first().click();
	await expect(updateAt).toHaveValue('23:30');
	await updateAt.fill('330');
	await updateAt.press('Enter');
	await expect(updateAt).toHaveValue('03:30');
	await prune.click();
	await expect(pruneAt).toHaveValue('05:30');

	await own.reload();
	await expect(replaced).not.toBeChecked();
	await expect(cache).toBeChecked();
	await expect(update).toBeChecked();
	await expect(updateAt).toHaveValue('03:30');
	await expect(prune).toBeChecked();
	await server.stop(own);
});

test('an alerts channel is added, kept, changed and deleted, and the events chosen', async ({
	open
}, info) => {
	// The channels and events last for the whole server.
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const own = await open({ baseURL: server.origin });
	await own.goto('/settings/alerts');
	// The demo's, on its first start.
	for (const name of ['SMTP', 'Telegram', 'Pushover'])
		await expect(own.getByRole('cell', { name, exact: true }).first()).toBeVisible();

	// One that fails says so at once, and its row keeps why; the toast does not come back.
	await own.getByRole('button', { name: 'Test Pushover' }).click();
	const toast = own.getByRole('alert').filter({ hasText: 'Could not send an alert' });
	await expect(toast).toBeVisible();
	await toast.getByRole('button', { name: 'Close' }).click();
	const failed = own.getByRole('row', { name: /Pushover/ }).getByRole('img', { name: 'Notice' });
	await expect(failed).toBeVisible();
	await own.reload();
	await expect(failed).toBeVisible();
	await expect(toast).toBeHidden();

	await own.getByRole('button', { name: 'Add channel' }).click();
	const dialog = own.getByRole('dialog');
	await dialog.getByRole('button', { name: 'Service' }).click();
	await own.getByRole('option', { name: 'ntfy' }).click();
	await expect(dialog.getByLabel('Name')).toHaveValue('ntfy');
	await dialog.getByLabel('Server').fill('https://ntfy.sh');
	await dialog.getByLabel('Topic').fill('not a topic');
	await dialog.getByRole('button', { name: 'Add' }).click();
	await expect(dialog.getByText('Use up to 64 letters')).toBeVisible();
	await dialog.getByLabel('Topic').fill('nixdeck-e2e');
	await dialog.getByLabel('Access token').fill('tk_secret');
	await dialog.getByRole('button', { name: 'Add' }).click();
	await expect(dialog).toBeHidden();
	const channel = own.getByRole('row', { name: /ntfy\.sh\/nixdeck-e2e/ });
	await expect(channel).toBeVisible();

	await own.reload();
	await channel.getByRole('button', { name: 'Open menu for ntfy' }).click();
	await own.getByRole('button', { name: 'Edit' }).click();
	await expect(dialog.getByLabel('Access token')).toHaveAttribute('placeholder', 'Unchanged');
	await dialog.getByLabel('Name').fill('Phone');
	await dialog.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByRole('cell', { name: 'Phone', exact: true })).toBeVisible();

	const update = own.getByRole('switch', { name: 'Update found' });
	await expect(update).not.toBeChecked();
	await update.click();
	await own.reload();
	await expect(update).toBeChecked();

	// The CPU's: a number past the range is kept at its end, and the steppers count once let go.
	await own.getByRole('switch', { name: 'CPU above' }).click();
	const percent = own.getByRole('spinbutton', { name: '%' }).first();
	const minutes = own.getByRole('spinbutton', { name: 'minutes' }).first();
	await percent.clear();
	await percent.pressSequentially('a1500');
	await expect(percent).toHaveValue('150');
	await percent.press('Enter');
	await expect(percent).toHaveValue('100');
	await minutes.press('ArrowUp');
	await expect(minutes).toHaveValue('6');
	await own.getByRole('button', { name: 'Increase' }).nth(1).click();
	await expect(minutes).toHaveValue('7');
	await own.reload();
	await expect(percent).toHaveValue('100');
	await expect(minutes).toHaveValue('7');

	await own.getByRole('button', { name: 'Open menu for Phone' }).click();
	await own.getByRole('button', { name: 'Delete' }).click();
	await own.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
	await expect(own.getByRole('cell', { name: 'Phone', exact: true })).toBeHidden();
	await server.stop(own);
});

test('a caret turns over while what it opens is open', async ({ page }) => {
	await page.goto('/settings/account');
	const trigger = page.getByRole('button', { name: 'Require password' });
	await expect(trigger.locator('.caret')).toHaveCSS('rotate', 'none');
	await trigger.click();
	await expect(trigger.locator('.caret')).toHaveCSS('rotate', '180deg');
});

test('from one page to another without reloading', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('link', { name: 'caddy', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Live logs' })).toBeVisible();
	await page.getByRole('link', { name: 'Settings' }).click();
	await expect(page.getByRole('heading', { name: 'Active sessions' })).toBeVisible();
	await page.getByRole('link', { name: 'Home', exact: true }).first().click();
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
});

test('the question before an update, and before a clean up', async ({ page }) => {
	await page.goto('/');
	await row(page, 'grafana').getByRole('button', { name: 'Update', exact: true }).click();
	const update = page.getByRole('dialog', { name: 'Update grafana?' });
	await expect(update).toContainText('New version found for grafana/grafana:latest.');
	await update.getByRole('button', { name: 'Cancel' }).click();
	await expect(page).toHaveURL(/\/$/);

	await page.getByRole('button', { name: 'Clean up images' }).click();
	const prune = page.getByRole('dialog', { name: 'Clean up images?' });
	await expect(prune).toContainText(
		'This deletes nginx:1.25, postgres:15, and 2 untagged images, freeing up to 749 MB.'
	);
	await prune.getByRole('button', { name: 'Cancel' }).click();
});

test('a clean up with nothing to delete says so', async ({ page }) => {
	await page.route('**/api/images/prunable', (route) => route.fulfill({ json: [] }));
	await page.goto('/');
	await page.getByRole('button', { name: 'Clean up images' }).click();
	const prune = page.getByRole('dialog', { name: 'Clean up images?' });
	await expect(prune).toContainText('Nothing to clean up: every image is in use.');
	await expect(prune.getByRole('button', { name: 'Delete' })).toBeDisabled();
});

test('a click inside the question leaves it open, one on the page around closes it', async ({
	page
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Clean up images' }).click();
	const prune = page.getByRole('dialog', { name: 'Clean up images?' });
	await prune.getByRole('heading').click();
	await expect(prune).toBeVisible();
	await page.mouse.click(5, 5);
	await expect(prune).toBeHidden();
	await expect(page).toHaveURL(/\/$/);
});

/** Narrows the table: a name is cut only once the buttons folded, its links are an icon and its
 *  ports gone, and it stays so when the numbers change. */
async function narrow(page: Page) {
	for (let width = 700; width >= 320; width -= 7) {
		await page.setViewportSize({ width, height: 800 });
		const read = () =>
			page.evaluate(async () => {
				await new Promise((r) => requestAnimationFrame(() => setTimeout(r)));
				const folded = document
					.querySelector<HTMLElement>('.held')!
					.dataset.fit!.includes('actions');
				const seen = (e: Element | null) => !!e?.getClientRects().length;
				return [...document.querySelectorAll('td.col-name .name')].map((n) => {
					const text = n.querySelector('.ellipsis')!;
					const all = document.createRange();
					all.selectNodeContents(text);
					return {
						name: text.textContent,
						cut: all.getBoundingClientRect().width > text.getBoundingClientRect().width + 0.05,
						folded,
						words: seen(n.querySelector('.whole')),
						ports: seen(n.querySelector('.spare'))
					};
				});
			});
		const before = await read();
		for (const n of before.filter((n) => n.cut))
			expect(n, `at ${width}px`).toMatchObject({ folded: true, words: false, ports: false });
		await page.evaluate(() => document.querySelector('.held tbody')!.append(new Comment()));
		await read();
		expect(await read(), `measured again at ${width}px`).toEqual(before);
	}
}

test('a container’s ports go, and its link shows after its name, as it is written', async ({
	open
}, info) => {
	const server = await startServer(info.parallelIndex, ['-auth', 'none']);
	const page = await open({ baseURL: server.origin, storageState: { cookies: [], origins: [] } });
	await page.goto('/settings/links');
	const add = page.getByRole('button', { name: 'Add link' });
	await expect(page.getByRole('switch', { name: 'Show ports' })).toBeChecked();
	await page.getByRole('switch', { name: 'Show ports' }).click();

	const pick = async (name: string) => {
		await add.click();
		await page.getByRole('button', { name, exact: true }).click();
		await expect(page.getByLabel(`Address for ${name}`)).toBeFocused();
	};
	const address = page.getByLabel('Address for caddy');
	await pick('caddy');
	await address.fill('javascript://x');
	await address.press('Enter');
	await expect(page.getByText('The address must start with')).toBeVisible();
	await address.fill('caddy.example.com');
	await address.press('Enter');
	await expect(address).toHaveValue('https://caddy.example.com');
	await expect(page.getByText('The address must start with')).toHaveCount(0);
	await page.getByLabel('Link name for caddy').fill('Site');
	await page.getByLabel('Link name for caddy').blur();
	// A group's containers', each by its name when it has no text.
	for (const name of ['paperless-db', 'paperless-web']) {
		await pick(name);
		await page.keyboard.type(`${name}.example.com`);
		await page.keyboard.press('Enter');
		await expect(page.getByLabel(`Address for ${name}`)).toHaveValue(`https://${name}.example.com`);
	}

	// A group's own comes before them.
	const group = page.getByLabel('Address for paperless (group)');
	await pick('paperless (group)');
	await group.fill('paperless.example.com');
	await group.press('Enter');
	await expect(group).toHaveValue('https://paperless.example.com');

	await page.goto('/');
	const site = page.getByRole('link', { name: 'Site', exact: true });
	await expect(site).toHaveAttribute('href', 'https://caddy.example.com');
	await expect(site).toHaveAttribute('target', '_blank');
	await expect(row(page, 'caddy').getByRole('link', { name: '443', exact: true })).toHaveCount(0);
	await expect(
		row(page, 'paperless').locator('.whole').getByRole('link', { name: 'paperless', exact: true })
	).toHaveAttribute('href', 'https://paperless.example.com');
	await expect(row(page, 'paperless').getByRole('button', { name: 'More links' })).toHaveText('+2');
	for (const path of ['/containers/caddy', '/stacks?file=caddy.nix']) {
		await page.goto(path);
		await expect(site).toBeVisible();
	}

	// Out of room, an icon takes the words' place before the title is cut; a group's opens a list.
	for (const [path, most] of [
		['/containers/caddy', 'Site'],
		['/containers/paperless', 'paperless']
	]) {
		await page.setViewportSize({ width: 1300, height: 800 });
		await page.goto(path);
		const card = page.locator('.info-card');
		const words = card.locator('.whole').getByRole('link', { name: most, exact: true });
		await expect(words).toBeVisible();
		const tall = (await words.boundingBox())!.height;
		const icon = card.locator('.tight .pill');
		let narrowed = false;
		for (let width = 700; width >= 320; width -= 10) {
			await page.setViewportSize({ width, height: 800 });
			await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => setTimeout(r))));
			const cut = await card
				.locator('.title .ellipsis')
				.evaluate((e) => e.scrollWidth > e.clientWidth);
			narrowed = await icon.isVisible();
			expect(await words.isVisible(), `${path} at ${width}px`).toBe(!narrowed);
			if (cut) expect(narrowed, `${path} at ${width}px`).toBe(true);
			if (narrowed) expect((await icon.boundingBox())!.height).toBeCloseTo(tall, 0);
		}
		if (path !== '/containers/paperless') continue;
		expect(narrowed).toBe(true);
		await icon.click();
		await expect(
			card.locator('.tight').getByRole('link', { name: 'paperless-db', exact: true })
		).toBeVisible();
	}
	// In the table too, each row for itself.
	await page.setViewportSize({ width: 1300, height: 800 });
	await page.goto('/');
	const cell = row(page, 'paperless').locator('.name');
	await expect(cell.locator('.whole')).toBeVisible();
	await narrow(page);
	await expect(cell.locator('.tight')).toBeVisible();
	await page.setViewportSize({ width: 1300, height: 800 });

	// With the ports too, which go last.
	await page.goto('/settings/links');
	await page.getByRole('switch', { name: 'Show ports' }).click();
	await page.goto('/');
	await expect(cell.locator('.spare')).toBeVisible();
	await narrow(page);
	await expect(cell.locator('.spare')).toBeHidden();
	await page.setViewportSize({ width: 1300, height: 800 });

	await page.goto('/settings/links');
	await page.getByRole('switch', { name: 'Open links in a new tab' }).click();
	await page.getByRole('button', { name: 'Delete the link of paperless-db' }).click();
	await expect(page.getByLabel('Address for paperless-db')).toHaveCount(0);
	// Emptied, the row stays to be written again.
	await page.getByLabel('Address for paperless-web').fill('');
	await page.getByLabel('Address for paperless-web').press('Enter');
	await page.goto('/');
	await expect(site).not.toHaveAttribute('target');
	await expect(row(page, 'paperless').getByRole('link', { name: 'paperless-web' })).toHaveCount(0);
	await server.stop(page);
});
