// What the images' updates say, as the user reads them: names between backticks, shown as code.
import type { Prunable, Updates, UpdateState } from './api.ts';
import { because } from './errors.ts';
import { bytes } from './format.ts';
import { CheckUpdatesIcon, UpdateIcon } from './icons.ts';
import type { Toast } from './toasts.svelte.ts';
import { displayName } from './units.ts';

/** A container's update, with its name. */
export type NamedUpdate = UpdateState & { name: string };

const code = (s: string) => `\`${s}\``;
const and = (parts: string[]) => new Intl.ListFormat('en', { type: 'conjunction' }).format(parts);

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

/**
 * The problems the updates' state holds: each update that failed, and the images not checked. While
 * tried again (updating, checking), one is not there, so a toast closed comes back if it fails again.
 */
export function updateToasts(updates: Updates): Toast[] {
	const failed: Toast[] = Object.entries(updates.units).flatMap(([unit, s]) =>
		s.status === 'failed'
			? [
					{
						key: `update-failed:${unit}`,
						kind: 'error',
						icon: UpdateIcon,
						text: because(`Could not update ${code(displayName({ name: unit }))}`, s.error ?? '')
					}
				]
			: []
	);
	if (updates.checking || !updates.unchecked?.length) return failed;
	const which = updates.unchecked.map((u) => `${code(u.image)} (${u.error})`).join(', ');
	return [
		...failed,
		{
			key: 'unchecked',
			kind: 'warn',
			icon: CheckUpdatesIcon,
			text: `Could not check for updates: ${which}`
		}
	];
}

/** How many named images a clean up spells out before it counts the rest. */
const named = 5;

/** What a prune is about to do; a string is why the list failed. */
export function pruneText(list: Prunable[] | string): string {
	if (typeof list === 'string') return because('Could not list the images', list);
	if (!list.length) return 'Nothing to clean up: every image is in use.';
	const names = list.flatMap((p) =>
		p.name ? [p.user ? `${code(p.name)} of ${code(p.user)}` : code(p.name)] : []
	);
	const cache = list.some((p) => p.buildCache);
	const untagged = list.filter((p) => !p.name && !p.buildCache).length;
	const parts = names.slice(0, named);
	if (names.length > named) parts.push(`${names.length - named} more`);
	if (untagged) parts.push(`${untagged} untagged ${untagged > 1 ? 'images' : 'image'}`);
	if (cache) parts.push('the build cache');
	const total = list.reduce((sum, p) => sum + p.size, 0);
	return `This deletes ${and(parts)}, freeing up to ${bytes(total)}.`;
}
