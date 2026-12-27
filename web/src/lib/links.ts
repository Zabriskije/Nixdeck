import type { ContainerLink } from './api.ts';
import { displayName, groupName } from './units.ts';

/** A link as shown: its container's service (a group's: its target), its words (none: an icon) and where it goes. */
export type ShownLink = { unit: string; label?: string; href: string };

/** The name of what a link is of: a container, or a group by its target. */
export const linkedName = (unit: string) =>
	unit.endsWith('.target') ? groupName(unit) : displayName({ name: unit });

/**
 * The links of containers and groups, in their order. Of several, one with no text shows the name of
 * what it is of, to tell them apart.
 */
export function shownLinks(units: string[], links: Record<string, ContainerLink>): ShownLink[] {
	const there = units.filter((u) => links[u]);
	return there.map((unit) => ({
		unit,
		label: links[unit].text || (there.length > 1 ? linkedName(unit) : undefined),
		href: links[unit].url
	}));
}
