// What every browser test shares: no page may throw or log an error, and each project changes only
// its own containers, as the projects run at once against one server.
import {
	test as base,
	expect,
	type BrowserContext,
	type BrowserContextOptions,
	type Locator,
	type Page
} from '@playwright/test';

export { expect };

/** Watches page for errors; the returned check fails the test on any. */
function watch(page: Page) {
	const errors: string[] = [];
	page.on('pageerror', (e) => {
		// WebKit's word for a resize that settles over two frames, as a window resized by the test.
		if (!e.message.startsWith('ResizeObserver loop')) errors.push(e.message);
	});
	page.on('console', (m) => {
		// A refused request is the test's to check, not an error of the page.
		if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) {
			errors.push(m.text());
		}
	});
	return () => expect(errors, 'errors on the page').toEqual([]);
}

export type Open = (options?: BrowserContextOptions) => Promise<Page>;

export const test = base.extend<{ open: Open }>({
	page: async ({ page }, use) => {
		const check = watch(page);
		await use(page);
		check();
	},
	/** Opens a page in a browser of its own (signed out unless options say), watched as page is. */
	open: async ({ browser, baseURL }, use) => {
		const opened: [BrowserContext, () => void][] = [];
		await use(async (options) => {
			const context = await browser.newContext({ baseURL, ...options });
			const page = await context.newPage();
			opened.push([context, watch(page)]);
			return page;
		});
		for (const [context, check] of opened) {
			await context.close();
			check();
		}
	}
});

/** The containers the running test's project acts on and edits. */
export const owned = () => owners[test.info().project.name] ?? owners.chromium;

/** The containers a project acts on and edits. immich, jellyfin and ntfy are left to all: they refuse to restart. */
type Owned = { acted: string; edited: string };
const owners: Record<string, Owned> = {
	chromium: { acted: 'grafana', edited: 'glance' },
	webkit: { acted: 'caddy', edited: 'immich' }
};

/** The containers table's row of a container. */
export const row = (page: Page, name: string) =>
	page.getByRole('row').filter({ has: page.getByRole('link', { name, exact: true }) });

/** The button named name in scope that shows: a folded twice of it waits hidden in a menu. */
export const button = (scope: Locator, name: string) =>
	scope.getByRole('button', { name, exact: true }).filter({ visible: true });

/** Writes text in the editor in place of all it holds: again when a slow browser settles the click's
 *  selection only after all was selected, and the text goes beside the old one. */
export async function retype(page: Page, editor: Locator, text: string) {
	const bare = (s: string) => s.replace(/\s/g, '');
	await expect(async () => {
		await editor.click();
		await page.keyboard.press('ControlOrMeta+A');
		await page.keyboard.insertText(text);
		expect(bare(await editor.innerText())).toBe(bare(text));
	}).toPass();
}

/** Holds back the answers of requests matching url until let go, to see the page wait for them. */
export async function holdBack(page: Page, url: string | RegExp) {
	let release!: () => void;
	const released = new Promise<void>((r) => (release = r));
	await page.route(url, async (route) => {
		await released;
		await route.continue();
	});
	return release;
}
