// Text trimmed to its letters is a shared component's work (TrimmedText, a card's title, a log's
// last line), never a view's: a view that trims its own words is one that can forget to.
import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from 'vitest';

const views = (dir: string): string[] =>
	readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
		e.isDirectory()
			? views(path.join(dir, e.name))
			: e.name.endsWith('.svelte')
				? [path.join(dir, e.name)]
				: []
	);

test('no view trims its own text', () => {
	const trims = views(import.meta.dirname).filter((f) =>
		/\btrim-text|text-box/.test(readFileSync(f, 'utf8'))
	);
	expect(trims.map((f) => path.relative(import.meta.dirname, f))).toEqual([]);
});
