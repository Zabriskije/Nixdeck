// What the images' updates say, as the user reads them: names between backticks, shown as code.
import type { Prunable, UpdateState } from './api.ts';
import { bytes } from './format.ts';

/** A container's update, with its name. */
export type NamedUpdate = UpdateState & { name: string };

const code = (s: string) => `\`${s}\``;
const images = (list: NamedUpdate[]) => [...new Set(list.map((s) => s.image))].map(code).join(', ');
const and = (parts: string[]) => new Intl.ListFormat('en', { type: 'conjunction' }).format(parts);

/** The update button's tooltip: under way, failed (refused is the server's refusal), or found. */
export function updateTip(states: NamedUpdate[], refused = ''): string {
	const updating = states.filter((s) => s.status === 'updating');
	if (updating.length) return `Updating ${images(updating)}…`;
	const failed = refused || states.find((s) => s.status === 'failed')?.error;
	if (failed) return `Update failed: ${failed}`;
	return `${states.length > 1 ? 'Updates' : 'Update'} available: ${images(states)}`;
}

/**
 * What an update brings: the new version, as its image says it, else the image. A group's names
 * each container.
 */
export function updateQuestion(states: NamedUpdate[], group: boolean): string {
	const taken = states.filter((s) => s.status !== 'updating');
	if (!group && taken.length === 1) {
		const [s] = taken;
		return s.version
			? `New version found: ${s.version}.`
			: `New version found for ${code(s.image)}.`;
	}
	const each = taken.map((s) => (s.version ? `${code(s.name)} ${s.version}` : code(s.name)));
	return `New ${taken.length > 1 ? 'versions' : 'version'} found: ${each.join(', ')}.`;
}

/** The check button's tooltip: refused is the server's refusal, unchecked what it could not ask. */
export function checkTip(o: {
	checking: boolean;
	refused: string;
	unchecked?: { image: string; error: string }[];
}): string {
	if (o.checking) return 'Checking for updates…';
	if (o.refused) return `Could not check for updates: ${o.refused}`;
	if (o.unchecked?.length) {
		const which = o.unchecked.map((u) => `${code(u.image)} (${u.error})`).join(', ');
		return `Could not check for updates: ${which}`;
	}
	return 'Check for updates';
}

/** How many named images a clean up spells out before it counts the rest. */
const named = 5;

/** What a prune is about to do; a string is why the list failed. */
export function pruneText(list: Prunable[] | string): string {
	if (typeof list === 'string') return `Could not list the images: ${list}.`;
	if (!list.length) return 'Nothing to clean up: every image is in use.';
	const names = list.flatMap((p) => (p.name ? [code(p.name)] : []));
	const untagged = list.length - names.length;
	const parts = names.slice(0, named);
	if (names.length > named) parts.push(`${names.length - named} more`);
	if (untagged) parts.push(`${untagged} untagged ${untagged > 1 ? 'images' : 'image'}`);
	const total = list.reduce((sum, p) => sum + p.size, 0);
	return `Deletes ${and(parts)}, freeing up to ${bytes(total)}.`;
}
