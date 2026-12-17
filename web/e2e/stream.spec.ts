// The live data: the page carries the first of it, then one stream keeps it current.
import { expect, test } from './fixtures.ts';

test('the first view asks for nothing, and the stream opens once', async ({ page }) => {
	const asked: string[] = [];
	page.on('request', (r) => {
		const path = new URL(r.url()).pathname;
		if (path.startsWith('/api/')) asked.push(path);
	});
	await page.goto('/');
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	await expect(page.locator('svg path.line').first()).toBeVisible();
	// A few readings come meanwhile: none of them may open the stream again.
	await page.waitForTimeout(6_000);
	// The containers' files and folder are asked for apart.
	expect(asked.filter((p) => p !== '/api/files' && p !== '/api/folder')).toEqual(['/api/events']);
});

test('the stream sends only the points the page lacks', async ({ page }) => {
	const after = page.waitForRequest(/\/api\/events/);
	await page.goto('/');
	expect(new URL((await after).url()).searchParams.get('after')).toMatch(/^\d+$/);
});
