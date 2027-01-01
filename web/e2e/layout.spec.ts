// Where things sit and how big they are, measured: never a comparison of screenshots.
import type { Locator, Page } from '@playwright/test';
import path from 'node:path';
import { TEST_DIR, TEST_PASSWORD } from './data.ts';
import { expect, holdBack, owned, retype, row, test } from './fixtures.ts';
import { startServer } from './server.ts';

const pages: [string, (page: Page) => Locator][] = [
	['/', (page) => page.getByRole('link', { name: 'caddy', exact: true })],
	['/containers/caddy', (page) => page.locator('.log-view .line').first()],
	['/containers/paperless', (page) => page.locator('.log-view .line').first()],
	['/stacks', (page) => page.locator('.cm-content')],
	[
		'/settings/account',
		// The sessions and the password's setting, each from an answer of its own.
		(page) =>
			page
				.locator('.card')
				.filter({ hasText: 'This browser' })
				.filter({ hasText: 'Require password' })
	],
	['/settings/images', (page) => page.getByRole('switch', { name: 'Update containers' })],
	['/settings/alerts', (page) => page.getByRole('switch', { name: 'Container failed' })],
	['/settings/links', (page) => page.getByRole('switch', { name: 'Show ports' })],
	['/settings/about', (page) => page.getByRole('link', { name: 'Open source licenses' })]
];

for (const [path, loaded] of pages) {
	test(`${path} fits the window, from a phone up`, async ({ page }) => {
		for (const width of [320, 375, 768, 1024, 1440]) {
			await page.setViewportSize({ width, height: 800 });
			await page.goto(path);
			await expect(loaded(page)).toBeVisible();
			const spill = await page.evaluate(() => {
				// Without the scrollbar's room, which clientWidth counts when nothing scrolls.
				const width = document.documentElement.getBoundingClientRect().width;
				const out = [...document.querySelectorAll('.card, header, main')].filter(
					(e) => e.getBoundingClientRect().right > width + 0.5
				);
				return { page: document.documentElement.scrollWidth - width, cards: out.length };
			});
			expect(spill, `at ${width}px`).toEqual({ page: 0, cards: 0 });
		}
	});
}

for (const [path, loaded] of pages) {
	test(`${path} keeps to the scale: cards’ room, controls’ heights, text’s sizes, no margins`, async ({
		page
	}) => {
		await page.goto(path);
		await expect(loaded(page)).toBeVisible();
		const off = await page.evaluate(() => {
			const probe = document.createElement('div');
			document.body.append(probe);
			/** A token's length, in px. */
			const px = (token: string) => {
				probe.style.width = `var(${token})`;
				return parseFloat(getComputedStyle(probe).width);
			};
			const pair = (size: string) => `${px(`--text-${size}`)}/${px(`--leading-${size}`)}`;
			const texts = new Set(['xs', 'sm', 'base', 'lg', 'xl', '2xl', 'mono'].map(pair));
			const card = px('--card-padding');
			const controls = new Set([px('--control-height'), px('--control-height-sm')]);
			probe.remove();

			const shown = (e: Element) => {
				const r = e.getBoundingClientRect();
				return r.width > 0 && r.height > 0 && getComputedStyle(e).visibility !== 'hidden';
			};
			const name = (e: Element) =>
				[e.tagName.toLowerCase(), ...[...e.classList].filter((c) => !c.startsWith('svelte-'))].join(
					'.'
				);
			const out: string[] = [];
			const all = [...document.querySelectorAll('body *')].filter(shown);
			const metrics = document.createElement('canvas').getContext('2d')!;

			// What shows: a frame (a border or a fill), an icon, or letters from their capitals' top
			// to their baseline.
			const inkOf = (e: Element) =>
				[...e.querySelectorAll('*')].flatMap((d) => {
					if (!shown(d) || d.closest('.sr-only, [popover]') || d.parentElement!.closest('svg'))
						return [];
					const ds = getComputedStyle(d);
					const r = d.getBoundingClientRect();
					const clear = (color: string) => color === 'rgba(0, 0, 0, 0)' || color === 'transparent';
					if (
						d.matches('svg, img, canvas') ||
						(parseFloat(ds.borderTopWidth) > 0 && !clear(ds.borderTopColor)) ||
						!clear(ds.backgroundColor)
					)
						return [{ top: r.top, bottom: r.bottom }];
					if (![...d.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim())) return [];
					// The capitals' height as the layout reads it, and the font's ascent and descent.
					const unit = document.createElement('span');
					unit.style.cssText = 'position: absolute; width: 1cap';
					d.append(unit);
					const cap = unit.getBoundingClientRect().width;
					unit.remove();
					metrics.font = `${ds.fontStyle} ${ds.fontWeight} ${ds.fontSize} ${ds.fontFamily}`;
					const m = metrics.measureText('H');
					const [ascent, descent] = [m.fontBoundingBoxAscent, m.fontBoundingBoxDescent];
					// An inline's box is its letters' ascent and descent, trimmed or not.
					if (ds.display === 'inline')
						return [{ top: r.top + ascent - cap, bottom: r.bottom - descent }];
					// Trimmed, the box ends at the baseline.
					if (ds.textBoxTrim && ds.textBoxTrim !== 'none')
						return [{ top: r.bottom - cap, bottom: r.bottom }];
					const half = (parseFloat(ds.lineHeight) - ascent - descent) / 2;
					return [{ top: r.top + half + ascent - cap, bottom: r.bottom - half - descent }];
				});

			for (const e of document.querySelectorAll('.card.normal')) {
				const s = getComputedStyle(e);
				const sides = [s.paddingTop, s.paddingRight, s.paddingBottom, s.paddingLeft];
				if (sides.some((p) => parseFloat(p) !== card)) out.push(`${name(e)} padding ${sides}`);
				// What shows sits at the padding: a box or row taller than what it holds would add
				// to it unseen.
				const ink = inkOf(e);
				if (!ink.length) continue;
				const box = e.getBoundingClientRect();
				const top = Math.min(...ink.map((d) => d.top));
				const bottom = Math.max(...ink.map((d) => d.bottom));
				const room = [
					top - box.top - parseFloat(s.borderTopWidth),
					box.bottom - parseFloat(s.borderBottomWidth) - bottom
				].map((n) => Math.round(n * 100) / 100);
				if (room.some((n) => Math.abs(n - card) > 0.5)) out.push(`${name(e)} shows at ${room}`);
			}
			// A box of lines that scrolls ends its last line at its padding, scrolled to the end.
			for (const e of document.querySelectorAll('.log-lines')) {
				e.scrollTop = e.scrollHeight;
				const last = [...e.querySelectorAll('.line')].at(-1);
				if (!last) continue;
				const ink = inkOf(last);
				const box = e.getBoundingClientRect();
				const room = box.top + e.clientHeight - Math.max(...ink.map((d) => d.bottom));
				if (Math.abs(room - card) > 0.5) out.push(`${name(e)} ends at ${room.toFixed(2)}`);
			}
			const fields = '.button, .input input, button[popovertarget^="select-"]';
			for (const e of document.querySelectorAll(fields)) {
				const h = e.getBoundingClientRect().height;
				if (shown(e) && !controls.has(h)) out.push(`${name(e)} height ${h}`);
			}
			for (const e of all) {
				// Lines written in a block of their own: code and keys take the size around them.
				if (e.closest('svg, code, kbd, .sr-only, .cm-editor')) continue;
				if (![...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim())) continue;
				const s = getComputedStyle(e);
				const text = `${parseFloat(s.fontSize)}/${parseFloat(s.lineHeight)}`;
				// A line trimmed to its letters is as tall as its size.
				if (!texts.has(text) && s.lineHeight !== s.fontSize) out.push(`${name(e)} text ${text}`);
			}
			// The space between blocks is what holds them: no margin above or below, but one pulled
			// past a padding, or a popover's from what opens it.
			for (const e of all) {
				if (e.matches('[popover], .dropdown hr') || e.closest('.cm-editor')) continue;
				const s = getComputedStyle(e);
				if (parseFloat(s.marginTop) > 0 || parseFloat(s.marginBottom) > 0)
					out.push(`${name(e)} margin ${s.marginTop} ${s.marginBottom}`);
			}
			return [...new Set(out)];
		});
		expect(off).toEqual([]);
	});
}

/** The distance between the centers of inner and outer, on each axis. */
async function offCenter(inner: Locator, outer: Locator) {
	const a = (await inner.boundingBox())!;
	const b = (await outer.boundingBox())!;
	return {
		x: Math.abs(a.x + a.width / 2 - (b.x + b.width / 2)),
		y: Math.abs(a.y + a.height / 2 - (b.y + b.height / 2))
	};
}

test('a placeholder spinner sits in the middle of what waits', async ({ page }) => {
	const file = await holdBack(page, /\/api\/folder\/[^/]+$/);
	await page.goto('/stacks');
	const spinner = page.locator('.card.none [role=status]');
	await expect(spinner).toBeVisible();
	const off = await offCenter(spinner, page.locator('.card.none'));
	expect(off.x).toBeLessThan(2);
	expect(off.y).toBeLessThan(2);
	file();
	await expect(spinner).toHaveCount(0);
});

test('a filter that matches nothing keeps the columns and the card’s height', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	const card = page.locator('.card:has(.containers-table)');
	const columns = page.locator('.containers-table th');
	const height = (await card.boundingBox())!.height;
	const count = await columns.count();
	await page.getByRole('textbox').fill('nothing-is-called-this');
	const empty = page.getByText('No containers found.');
	await expect(empty).toBeVisible();
	await expect(columns).toHaveCount(count);
	expect((await card.boundingBox())!.height).toBeCloseTo(height, 0);
	// Its sentence as far from the table's sides as a card's content from the card's, centered.
	const room = await empty.evaluate((e) => {
		const probe = document.createElement('div');
		probe.style.padding = 'var(--card-padding)';
		document.body.append(probe);
		const card = parseFloat(getComputedStyle(probe).paddingLeft);
		probe.remove();
		const cs = getComputedStyle(e);
		return {
			start: parseFloat(cs.paddingLeft) - card,
			end: parseFloat(cs.paddingRight) - card,
			align: cs.textAlign
		};
	});
	expect(room).toEqual({ start: 0, end: 0, align: 'center' });
});

test('a chart’s tip stays inside the window at its edges', async ({ page, hasTouch }) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/');
	const chart = page.locator('.chart').first();
	await expect(chart.locator('path.line').first()).toBeVisible();
	const box = (await chart.boundingBox())!;
	const width = page.viewportSize()!.width;
	for (const x of [box.x + 1, box.x + box.width - 1]) {
		await page.mouse.move(x, box.y + box.height / 2);
		const tip = page.locator('.tip:popover-open').first();
		await expect(tip).toBeVisible();
		const t = (await tip.boundingBox())!;
		expect(t.x).toBeGreaterThanOrEqual(0);
		expect(t.x + t.width).toBeLessThanOrEqual(width);
	}
});

test('a state beside a title leaves the title’s line as it is', async ({ page }) => {
	const line = async (file: string) => {
		await page.goto(`/stacks?file=${file}`);
		const heading = page.getByRole('heading', { level: 2 });
		await expect(page.locator('.cm-content')).toBeVisible();
		const box = (await heading.boundingBox())!;
		const title = (await heading.locator('.title').boundingBox())!;
		return { height: box.height, title: title.y - box.y };
	};
	// grafana is Manual in the demo, caddy Autostart: only the first has a state beside it.
	expect(await line('grafana.nix')).toEqual(await line('caddy.nix'));
});

test('a button beside a title card’s name leaves the card as tall', async ({ page, isMobile }) => {
	test.skip(isMobile, 'on a phone the facts wrap by what they say');
	// caddy has an update in the demo, so its Update button beside the name; ntfy has none.
	const height = async (name: string, updates: number) => {
		await page.goto(`/containers/${name}`);
		await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Update', exact: true })).toHaveCount(updates);
		return (await page.locator('.info-card').boundingBox())!.height;
	};
	expect(await height('caddy', 1)).toBe(await height('ntfy', 0));
});

test('ports in a title card leave it as tall as one without', async ({ page, isMobile }) => {
	test.skip(isMobile, 'on a phone the facts wrap by what they say');
	// paperless has ports in the demo; jellyfin has failed, so none.
	const height = async (name: string, ports: number) => {
		await page.goto(`/containers/${name}`);
		await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
		const card = page.locator('.info-card');
		await expect(card.getByRole('img', { name: 'Ports' })).toHaveCount(ports);
		return (await card.boundingBox())!.height;
	};
	expect(await height('paperless', 1)).toBe(await height('jellyfin', 0));
});

test('a group’s row, open, keeps the rows’ height, its containers’ dots after the arrow', async ({
	page
}) => {
	await page.goto('/');
	await row(page, 'paperless')
		.getByRole('button', { name: /Show paperless/ })
		.click();
	const height = async (name: string) => (await row(page, name).boundingBox())!.height;
	expect(await height('paperless')).toBe(await height('caddy'));
	expect(await height('paperless-db')).toBe(await height('caddy'));
	const dot = async (name: string) =>
		(await row(page, name).locator('.dot').first().boundingBox())!.x;
	const arrow = (await row(page, 'paperless-db').locator('.branch').boundingBox())!;
	expect(arrow.x).toBeCloseTo(await dot('caddy'), 0);
	expect(await dot('paperless-db')).toBeGreaterThan(arrow.x + arrow.width);
});

test('a group’s arrow keeps its tooltip as far as a row’s other buttons do', async ({
	page,
	hasTouch
}) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/');
	const gap = async (button: import('@playwright/test').Locator, text: RegExp) => {
		await button.hover();
		const bubble = page.getByRole('tooltip').filter({ hasText: text });
		await expect(bubble).toBeVisible();
		const b = (await button.boundingBox())!;
		const t = (await bubble.boundingBox())!;
		await page.mouse.move(0, 0);
		await expect(bubble).toBeHidden();
		return t.y >= b.y + b.height ? t.y - (b.y + b.height) : b.y - (t.y + t.height);
	};
	const arrow = await gap(
		row(page, 'paperless').getByRole('button', { name: /Show paperless/ }),
		/Show its containers/
	);
	const bell = await gap(
		row(page, 'caddy').getByRole('button', { name: 'Turn off alerts' }),
		/Turn off alerts/
	);
	expect(arrow).toBeCloseTo(bell, 0);
});

test('a tooltip that wraps is as wide as its widest line', async ({ page, hasTouch }) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/');
	await row(page, 'jellyfin').getByRole('img', { name: 'Not managed' }).hover();
	const bubble = page.getByRole('tooltip').filter({ hasText: 'declared outside' });
	await expect(bubble).toBeVisible();
	const { box, line } = await bubble.evaluate((el) => {
		const range = document.createRange();
		range.selectNodeContents(el);
		const rects = [...range.getClientRects()];
		const s = getComputedStyle(el);
		return {
			box: (el as HTMLElement).offsetWidth,
			line:
				Math.max(...rects.map((r) => r.right)) -
				Math.min(...rects.map((r) => r.left)) +
				parseFloat(s.paddingLeft) +
				parseFloat(s.paddingRight) +
				parseFloat(s.borderLeftWidth) +
				parseFloat(s.borderRightWidth)
		};
	});
	expect(box - line).toBeLessThan(2);
});

test('a tooltip beside a title card’s name keeps its distance from what it is over', async ({
	page,
	hasTouch
}) => {
	test.skip(hasTouch, 'hovered with a mouse');
	await page.goto('/containers/caddy');
	const dot = page.getByRole('heading', { level: 1 }).locator('.dot').first();
	await dot.hover();
	const bubble = page.getByRole('tooltip').filter({ visible: true });
	await expect(bubble).toBeVisible();
	const over = (await dot.boundingBox())!;
	const box = (await bubble.boundingBox())!;
	const gap = Math.max(over.y - (box.y + box.height), box.y - (over.y + over.height));
	expect(gap).toBeGreaterThan(4);
});

test('the bar drops the theme, then the stacks, and keeps the logo whole', async ({ page }) => {
	await page.goto('/');
	await expect(page.locator('.navbar').getByRole('link', { name: 'Stack editor' })).toBeVisible();
	const first: Record<string, number> = {};
	// The page's width, without the scrollbar's room: none on a Mac, some on Linux.
	const scrollbar = await page.evaluate(
		() => innerWidth - document.documentElement.getBoundingClientRect().width
	);
	for (let width = 400; width >= 240; width -= 2) {
		await page.setViewportSize({ width: width + scrollbar, height: 800 });
		// The bar fits itself when it sees its new size.
		await page.evaluate(
			() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
		);
		const state = await page.locator('.navbar').evaluate((bar) => {
			const box = (el: Element) => el.getBoundingClientRect();
			const logo = box(bar.querySelector('.logo svg')!);
			const end = box(bar.querySelector('.end')!);
			const shown = (label: string) =>
				!!bar.querySelector(`[aria-label="${label}"]`)?.getClientRects().length;
			return {
				theme: !!bar.querySelector('.theme button')?.getClientRects().length,
				stacks: shown('Stack editor'),
				settings: shown('Settings'),
				logo: logo.width,
				fits:
					logo.right <= end.left &&
					end.right <= box(bar).right - parseFloat(getComputedStyle(bar).paddingRight) + 0.01
			};
		});
		expect(state.settings, `at ${width}px`).toBe(true);
		expect(state.fits, `at ${width}px`).toBe(true);
		first.logo ??= state.logo;
		expect(state.logo, `at ${width}px`).toBeCloseTo(first.logo, 1);
		if (!state.theme) first.theme ??= width;
		if (!state.stacks) first.stacks ??= width;
	}
	expect(first.theme).toBeGreaterThan(first.stacks);
});

test('a file’s controls go below its title only when it would be cut, the choice on top', async ({
	page
}) => {
	const card = page.locator('.info-card').nth(1);
	const place = async (width: number) => {
		await page.setViewportSize({ width, height: 800 });
		await page.goto('/stacks?file=caddy.nix');
		await expect(card.getByRole('button', { name: 'State' })).toBeVisible();
		return card.evaluate((c) => {
			const box = (sel: string) => c.querySelector(sel)!.getBoundingClientRect();
			const buttons = [...c.querySelectorAll('.tools .button')].map(
				(b) => b.getBoundingClientRect().width
			);
			return {
				below: box('.end').top >= box('.main').bottom - 1,
				over: box('.tools').right > c.getBoundingClientRect().right + 0.5,
				squeezed: buttons.some((w) => w < buttons[0]),
				choiceOnTop: box('.trigger').bottom <= box('.tools .button').top + 0.5
			};
		});
	};
	// caddy's title fits beside them well below the width the list leaves room for.
	expect(await place(600)).toMatchObject({ below: false, over: false, squeezed: false });
	expect(await place(300)).toEqual({
		below: true,
		over: false,
		squeezed: false,
		choiceOnTop: true
	});
});

test('a long file name ends in an ellipsis in the list and breaks in a dialog', async ({
	page
}) => {
	const long = 'a' + 'very'.repeat(20);
	// Wide enough for the list beside the file.
	await page.setViewportSize({ width: 1300, height: 800 });
	await page.goto('/stacks');
	await page.getByRole('button', { name: 'New file' }).first().click();
	await page
		.getByRole('dialog', { name: 'New file' })
		.getByRole('textbox', { name: 'Name' })
		.fill(long);
	await page.getByRole('button', { name: 'Create' }).click();
	const list = page.locator('.side-list');
	const name = list.locator('.ellipsis', { hasText: long });
	await expect(name).toBeVisible();
	expect(await list.evaluate((l) => l.scrollWidth - l.clientWidth)).toBe(0);
	expect(await name.evaluate((n) => n.scrollWidth > n.clientWidth)).toBe(true);

	await page.getByRole('button', { name: 'Discard the changes' }).click();
	const dialog = page.getByRole('dialog', { name: `Discard ${long}?` });
	await expect(dialog).toBeVisible();
	expect(await dialog.evaluate((d) => d.scrollWidth - d.clientWidth)).toBe(0);
	await dialog.getByRole('button', { name: 'Discard' }).click();
});

test('the editor is as tall as its file, and the list as its names, in a short window', async ({
	page
}) => {
	for (const width of [1300, 390]) {
		await page.setViewportSize({ width, height: 300 });
		await page.goto('/stacks');
		const scroller = page.locator('.card.none .cm-scroller');
		await expect(scroller).toBeVisible();
		// Shorter than the page: the page scrolls, not the editor.
		expect(await page.evaluate(() => document.documentElement.scrollHeight > innerHeight)).toBe(
			true
		);
		// The page's gap between its cards.
		const gap = await page.evaluate(
			() =>
				document.querySelector('main > .side-nav')!.getBoundingClientRect().top -
				document.querySelector('main')!.firstElementChild!.getBoundingClientRect().bottom
		);
		expect(gap, `at ${width}px`).toBeCloseTo(16, 0);
		// Every line drawn: nothing scrolls inside the editor.
		expect(await scroller.evaluate((s) => s.scrollHeight - s.clientHeight)).toBeLessThanOrEqual(1);
		const list = page.locator('.side-list');
		if (await list.isVisible()) {
			expect(await list.evaluate((l) => l.scrollHeight - l.clientHeight)).toBeLessThanOrEqual(1);
			// As tall as its names, not stretched to the editor's.
			const below = await list.evaluate(
				(l) => l.getBoundingClientRect().bottom - l.lastElementChild!.getBoundingClientRect().bottom
			);
			expect(below).toBeLessThan(16);
		}
	}
});

test('a title card’s buttons fold only when they no longer fit, and leave their room', async ({
	page
}) => {
	await page.goto('/containers/caddy');
	const card = page.locator('.info-card');
	await expect(card.locator('.buttons')).toBeAttached();
	let wide = 0;
	let fold: number | undefined;
	let cut: number | undefined;
	for (let width = 700; width >= 260; width -= 2) {
		await page.setViewportSize({ width, height: 800 });
		// The card fits itself when it sees its new size.
		await page.evaluate(
			() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
		);
		const state = await card.evaluate((c) => {
			const title = c.querySelector('.heading .ellipsis')!;
			const buttons = c.querySelector('.buttons')!;
			// The title line: the name, cut or not, with what sits beside it.
			const line = document.createRange();
			line.selectNodeContents(c.querySelector('.heading')!);
			const cutBy = title.scrollWidth - title.clientWidth;
			const s = getComputedStyle(c);
			return {
				folded: getComputedStyle(buttons).display === 'none',
				buttons: c.querySelector('.fold')!.getBoundingClientRect().width,
				// Where the buttons would start if the title line kept all it needs, and 2rem after it.
				room:
					c.getBoundingClientRect().right -
					parseFloat(s.paddingRight) -
					parseFloat(s.borderRightWidth) -
					(line.getBoundingClientRect().right + cutBy + 32),
				cut: title.scrollWidth > title.clientWidth,
				// What the title and the facts leave unused beside the menu, once folded.
				spare:
					c.querySelector('.end')!.getBoundingClientRect().left -
					c.querySelector('.main')!.getBoundingClientRect().right -
					32
			};
		});
		if (!state.folded) wide = state.buttons;
		else if (fold === undefined) {
			fold = width;
			expect(state.room, `at ${width}px`).toBeLessThan(wide);
		}
		if (state.folded) expect(state.spare, `at ${width}px`).toBeLessThan(1);
		if (state.cut) cut ??= width;
	}
	expect(fold).toBeDefined();
	if (cut !== undefined) expect(cut).toBeLessThan(fold!);
});

test('a card head’s tools sit as close as a field’s buttons', async ({ page, isMobile }) => {
	const gap = async (left: Locator, right: Locator) => {
		const [a, b] = [await left.boundingBox(), await right.boundingBox()];
		return b!.x - (a!.x + a!.width);
	};
	await page.goto('/');
	const head = page.locator('.card-head', { hasText: 'Containers' });
	const check = head.getByRole('button', { name: 'Check for updates' });
	const prune = head.getByRole('button', { name: 'Clean up images' });
	const filter = head.locator('.filter');
	expect(await gap(check, prune)).toBeCloseTo(8, 0);
	// Narrow, on a line of their own, the buttons go after the filter.
	if (isMobile) expect(await gap(filter, check)).toBeCloseTo(8, 0);
	else expect(await gap(prune, filter)).toBeCloseTo(8, 0);
});

test('the settings list their sections beside the page, and as a choice above it when narrow', async ({
	page
}) => {
	await page.setViewportSize({ width: 1300, height: 800 });
	await page.goto('/settings/account');
	const list = page.locator('.side-list');
	const card = page.locator('.card:has(> .card-head h2)');
	await expect(card.getByRole('heading', { name: 'Account', level: 2 })).toBeVisible();
	const [l, c] = [await list.boundingBox(), await card.boundingBox()];
	// Beside it, tops in line.
	expect(l!.x + l!.width).toBeLessThan(c!.x);
	expect(Math.abs(l!.y - c!.y)).toBeLessThanOrEqual(1);

	await page.setViewportSize({ width: 390, height: 800 });
	await expect(list).toBeHidden();
	const pick = page.locator('.side-pick');
	await expect(pick).toBeVisible();
	const [p, c2] = [await pick.boundingBox(), await card.boundingBox()];
	expect(p!.y + p!.height).toBeLessThanOrEqual(c2!.y);
	// The choice takes the page's width.
	expect(Math.abs(p!.width - c2!.width)).toBeLessThanOrEqual(1);

	await pick.getByRole('button').click();
	await page.getByRole('option', { name: 'Images' }).click();
	await expect(page).toHaveURL(/\/settings\/images$/);
	await expect(card.getByRole('heading', { name: 'Images', level: 2 })).toBeVisible();
});

test('Convert to Nix sits in the editor card’s top end corner', async ({ page }) => {
	await page.goto(`/stacks?file=${owned().edited}.nix`);
	const editor = page.locator('.cm-content');
	await expect(editor).toContainText('virtualisation.oci-containers');
	await retype(page, editor, 'services:\n  web:\n    image: nginx\n');
	const button = (await page.getByRole('button', { name: 'Convert to Nix' }).boundingBox())!;
	const card = (await page.locator('.card.none').boundingBox())!;
	const end = card.x + card.width - (button.x + button.width);
	const top = button.y - card.y;
	expect(end).toBeGreaterThan(0);
	expect(top).toBeCloseTo(end, 0);
});

test('the alerts’ events are evenly spaced, and a number’s steppers as far from its edges', async ({
	page
}) => {
	// Wide: narrow, a threshold's fields take a line of their own under its switch.
	await page.setViewportSize({ width: 1300, height: 900 });
	await page.goto('/settings/alerts');
	const switches = page.locator('.events').getByRole('switch');
	await expect(switches.first()).toBeVisible();
	const tops = await switches.evaluateAll((all) => all.map((s) => s.getBoundingClientRect().top));
	const steps = tops.slice(1).map((t, i) => t - tops[i]);
	for (const s of steps) expect(s).toBeCloseTo(steps[0], 0);

	const field = page.getByRole('spinbutton', { name: 'minutes' }).first();
	const [f, up, down] = [
		(await field.boundingBox())!,
		(await page.getByRole('button', { name: 'Increase' }).nth(1).boundingBox())!,
		(await page.getByRole('button', { name: 'Decrease' }).nth(1).boundingBox())!
	];
	const end = f.x + f.width - (up.x + up.width);
	expect(end).toBeCloseTo(4, 0);
	expect(up.y - f.y).toBeCloseTo(end, 0);
	expect(f.y + f.height - (down.y + down.height)).toBeCloseTo(end, 0);
	// Three digits, the room before them, the same after, the steppers and their edge.
	const digits = await field.evaluate((e) => {
		const cs = getComputedStyle(e);
		const probe = document.createElement('span');
		probe.style.fontFamily = cs.fontFamily;
		probe.style.fontSize = cs.fontSize;
		probe.style.fontWeight = cs.fontWeight;
		probe.style.fontVariantNumeric = cs.fontVariantNumeric;
		probe.textContent = '000';
		document.body.append(probe);
		const w = probe.getBoundingClientRect().width;
		probe.remove();
		return w;
	});
	// As much room after the three digits, to the arrow drawn, as before them: the field's inset.
	const inset = await field.evaluate((e) => parseFloat(getComputedStyle(e).paddingInlineStart));
	const arrow = (await page
		.getByRole('button', { name: 'Increase' })
		.nth(1)
		.locator('path')
		.boundingBox())!;
	expect(arrow.x - (f.x + 1 + inset + digits)).toBeCloseTo(inset, 0);
	// Three digits show whole, not cut short.
	expect(
		await field.evaluate((e: HTMLInputElement) => {
			e.value = '100';
			return e.scrollWidth <= e.clientWidth;
		})
	).toBe(true);
});

test('an alerts threshold’s fields go under its switch when narrow, each on its own line when they do not fit, the switches where they were', async ({
	page
}) => {
	await page.setViewportSize({ width: 1300, height: 900 });
	await page.goto('/settings/alerts');
	const cpu = page.getByRole('switch', { name: 'CPU above' });
	const percent = page.getByRole('spinbutton', { name: '% for' }).first();
	const minutes = page.getByRole('spinbutton', { name: 'minutes' }).first();
	await expect(cpu).toBeVisible();
	const fromTop = async () =>
		(await cpu.boundingBox())!.y - (await page.locator('.events').boundingBox())!.y;
	const wide = await fromTop();
	expect((await percent.boundingBox())!.y).toBeLessThan((await cpu.boundingBox())!.y);

	for (const [width, oneLine] of [
		[390, true],
		[320, false]
	] as const) {
		await page.setViewportSize({ width, height: 900 });
		const [s, p, m] = [
			(await cpu.boundingBox())!,
			(await percent.boundingBox())!,
			(await minutes.boundingBox())!
		];
		expect(p.y, `at ${width}px`).toBeGreaterThan(s.y + s.height);
		if (oneLine) expect(m.y, `at ${width}px`).toBeCloseTo(p.y, 0);
		else expect(m.y, `at ${width}px`).toBeGreaterThan(p.y + p.height);
		expect(await fromTop(), `at ${width}px`).toBeCloseTo(wide, 0);
	}
});

test('the images’ times are in a column beside their switches, and under them when narrow', async ({
	page
}) => {
	await page.setViewportSize({ width: 1300, height: 900 });
	await page.goto('/settings/images');
	const update = page.getByRole('switch', { name: 'Update containers' });
	const at = page.getByLabel('Time', { exact: true });
	await expect(update).toBeVisible();
	const boxes = async () => [
		(await update.boundingBox())!,
		(await at.nth(0).boundingBox())!,
		(await at.nth(1).boundingBox())!
	];
	let [s, first, second] = await boxes();
	expect(first.y + first.height / 2).toBeCloseTo(s.y + s.height / 2, 0);
	expect(second.x).toBeCloseTo(first.x, 0);

	await page.setViewportSize({ width: 390, height: 900 });
	[s, first, second] = await boxes();
	expect(first.y).toBeGreaterThan(s.y + s.height);
	expect(second.x).toBeCloseTo(first.x, 0);
});

test('a dialog sits above the middle, and fills a short window before it scrolls', async ({
	page
}) => {
	await page.setViewportSize({ width: 1024, height: 800 });
	await page.goto('/settings/alerts');
	await page.getByRole('button', { name: 'Add channel' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();
	let d = (await dialog.boundingBox())!;
	expect(d.y + d.height / 2).toBeLessThan(400);

	await dialog.getByRole('button', { name: 'Service' }).click();
	await page.getByRole('option', { name: 'Signal' }).click();
	await page.setViewportSize({ width: 1024, height: 400 });
	d = (await dialog.boundingBox())!;
	expect(d.y).toBeGreaterThanOrEqual(8);
	expect(400 - (d.y + d.height)).toBeGreaterThanOrEqual(8);
	expect(400 - (d.y + d.height)).toBeLessThanOrEqual(24);
	expect(await dialog.evaluate((e) => e.scrollHeight > e.clientHeight)).toBe(true);

	// A link in text: the text's color, underlined.
	const link = await dialog.getByRole('link', { name: 'Setup guide' }).evaluate((e) => {
		const cs = getComputedStyle(e);
		return {
			line: cs.textDecorationLine,
			color: cs.color === getComputedStyle(document.body).color
		};
	});
	expect(link).toEqual({ line: 'underline', color: true });
});

test('a toast’s link sits after its text, the toast within the window', async ({ open }, info) => {
	// Another browser's sign-in toasts every page signed in: on a server of its own.
	const server = await startServer(info.parallelIndex, [
		'-password-file',
		path.join(TEST_DIR, 'declared')
	]);
	const signIn = async () => {
		const page = await open({ baseURL: server.origin, storageState: { cookies: [], origins: [] } });
		await page.goto('/');
		await page.getByPlaceholder('Password').fill(TEST_PASSWORD);
		await page.getByRole('button', { name: 'Sign in' }).click();
		await expect(page.getByRole('heading', { name: 'Containers' })).toBeVisible();
		return page;
	};
	const page = await signIn();
	const other = await signIn();
	const toast = page.getByRole('status').filter({ hasText: /New sign-in from/ });
	await expect(toast).toBeVisible();
	const box = (await toast.boundingBox())!;
	const width = page.viewportSize()!.width;
	expect(box.x).toBeGreaterThanOrEqual(0);
	expect(box.x + box.width).toBeLessThanOrEqual(width);
	const { lineEnd, start, link } = await toast.locator('.text').evaluate((el) => {
		const anchor = el.querySelector('a')!;
		// The text alone: from the start to the link.
		const range = document.createRange();
		range.setStart(el, 0);
		range.setEndBefore(anchor);
		const rects = [...range.getClientRects()].filter((r) => r.width > 0);
		const a = anchor.getBoundingClientRect();
		return {
			lineEnd: rects.at(-1)!,
			start: el.getBoundingClientRect().x,
			link: { x: a.x, y: a.y, height: a.height }
		};
	});
	// After the text: on its last line, or at the start of the next when it does not fit there.
	if (link.y < lineEnd.y + lineEnd.height - 1) {
		expect(link.x).toBeGreaterThan(lineEnd.x + lineEnd.width - 1);
	} else {
		expect(link.x).toBeCloseTo(start, 0);
	}
	await server.stop(page, other);
});

test('the containers’ names stay whole until all else has given way, in its order', async ({
	page
}) => {
	await page.goto('/');
	await expect(page.getByRole('link', { name: 'caddy', exact: true })).toBeVisible();
	const steps = ['figures', 'disk', 'net', 'memory', 'cpu', 'actions'];
	let last = -1;
	for (let width = 1400; width >= 320; width -= 20) {
		await page.setViewportSize({ width, height: 800 });
		await page.evaluate(
			() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
		);
		const state = await page.locator('.held').evaluate((held) => {
			const frame = held.querySelector('table')!.parentElement!;
			const cut = [...held.querySelectorAll('td.col-name .ellipsis')].some(
				(a) => a.scrollWidth > a.clientWidth
			);
			const bars = [...held.querySelectorAll('.meter .bar > *')].some(
				(b) => b.getClientRects().length
			);
			// Without their bars, CPU and Memory are as wide as their header.
			const slack = ['cpu', 'memory'].map((col) => {
				const th = held.querySelector<HTMLElement>(`th.col-${col}`)!;
				if (!th.getClientRects().length) return 0;
				const button = th.querySelector('.button')!.getBoundingClientRect().width;
				return (
					th.getBoundingClientRect().width - button - parseFloat(getComputedStyle(th).paddingLeft)
				);
			});
			return {
				fit: held.dataset.fit ? held.dataset.fit.split(' ') : [],
				cut,
				bars,
				slack,
				over: frame.scrollWidth > frame.clientWidth
			};
		});
		const at = `at ${width}px`;
		expect(state.over, at).toBe(false);
		// Each step on top of those before it, never back while narrowing.
		expect(state.fit, at).toEqual(steps.slice(0, state.fit.length));
		expect(state.fit.length, at).toBeGreaterThanOrEqual(last);
		last = state.fit.length;
		if (state.cut) expect(state.fit.length, at).toBe(steps.length);
		if (!state.fit.length) expect(state.bars, at).toBe(true);
		else {
			expect(state.bars, at).toBe(false);
			for (const s of state.slack) expect(s, at).toBeLessThan(0.5);
		}
	}
	expect(last).toBe(steps.length);
});

test('a field’s clear button is as far from its end as from its top and bottom', async ({
	page
}) => {
	await page.goto('/');
	const field = page.getByRole('textbox');
	await field.fill('caddy');
	const clear = page.getByRole('button', { name: 'Clear' });
	const f = (await field.boundingBox())!;
	const c = (await clear.boundingBox())!;
	const end = f.x + f.width - (c.x + c.width);
	expect(c.y - f.y).toBeCloseTo(end, 1);
	expect(f.y + f.height - (c.y + c.height)).toBeCloseTo(end, 1);
});

test('a title with a description stays where it is when what is beside it goes below', async ({
	page
}) => {
	for (const path of [
		'/settings/account',
		'/settings/images',
		'/settings/alerts',
		'/settings/links'
	]) {
		let first: string | undefined;
		for (let width = 1300; width >= 320; width -= 20) {
			await page.setViewportSize({ width, height: 800 });
			if (first === undefined) {
				await page.goto(path);
				await expect(page.locator('.section').first()).toBeVisible();
			}
			// Without a description, a title may center on what is beside it.
			const where = await page
				.locator('.section:has(> .card-head > .heading > .description)')
				.evaluateAll((sections) =>
					sections
						.map((s) => {
							const top = s.getBoundingClientRect().top;
							return [...s.querySelectorAll(':scope > .card-head > .heading > *')]
								.map((e) => (e.getBoundingClientRect().top - top).toFixed(2))
								.join(',');
						})
						.join(' ')
				);
			first ??= where;
			expect(where, `${path} at ${width}px`).toBe(first);
		}
	}
});

test('a long menu shows eight choices and scrolls, or shrinks to stay off the window’s edges', async ({
	page
}) => {
	for (const [width, height] of [
		[1300, 1000],
		[1300, 500],
		[1300, 300],
		[390, 844],
		[320, 500]
	]) {
		await page.setViewportSize({ width, height });
		await page.goto('/settings/links');
		await page.getByRole('button', { name: 'Add link' }).click();
		const list = page.locator('.dropdown:popover-open');
		await expect(list).toBeVisible();
		const at = `at ${width}x${height}`;
		const m = await list.evaluate((l) => {
			const box = l.getBoundingClientRect();
			const items = [...l.querySelectorAll('.popover-item')].map((i) => i.getBoundingClientRect());
			return {
				all: items.length,
				whole: items.filter((i) => i.top >= box.top && i.bottom <= box.bottom).length,
				scrolls: l.scrollHeight > l.clientHeight,
				edge: Math.min(box.top, box.left, innerHeight - box.bottom, innerWidth - box.right)
			};
		});
		expect(m.all, at).toBeGreaterThan(8);
		expect(m.scrolls, at).toBe(true);
		expect(m.edge, at).toBeGreaterThanOrEqual(8 - 0.5);
		if (height > 800) expect(m.whole, at).toBe(8);
		else expect(m.whole, at).toBeLessThanOrEqual(8);
	}
});
