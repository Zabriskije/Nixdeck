// Why the app may not change a file's state, as the user reads it: names between backticks,
// shown as code (CodeText).
import type { Dependent, Unmanaged } from './api.ts';

const code = (name: string) => `\`${name}\``;

export const outside = 'Not managed by Sysdeck: declared outside the stack folder.';

export function unmanaged(u: Unmanaged): string {
	const container = code(u.container ?? '');
	switch (u.reason) {
		case 'conditional':
			return `Uses ${code(u.mk ?? 'mkIf')}: Sysdeck can't tell which containers it declares. Declare them plainly.`;
		case 'shared':
			return `${container} is also declared ${u.file ? `in ${code(u.file)}` : 'outside the stack folder'}: rename one, or remove it from a file.`;
		case 'dependsOutside': {
			const needs = code(u.needs ?? '');
			return u.file
				? `${container} needs ${needs}, in ${code(u.file)}: put them in one file, as a group.`
				: `${container} needs ${needs}, declared outside the stack folder: move ${needs} into this file.`;
		}
		case 'groups':
			return 'Has more than one group (target): split them into files.';
		case 'notInGroup':
			return `${container} is not part of the group ${code(u.group ?? '')}: add it to the group, or move it to its own file.`;
		case 'noGroup':
			return 'Has more containers but no group: add a target, or split them into files.';
	}
}

export function neededBy(dependents: Dependent[], deleting = false): string {
	const names = dependents.map(
		(d) => `${code(d.name)} (${d.file ? code(d.file) : 'outside the stack folder'})`
	);
	return `Needed by ${names.join(', ')}: ${deleting ? 'deleting it' : 'Disabled'} would break the rebuild.`;
}

/** Why only Disabled may be chosen for a file that sets `autoStart` itself. */
export const ownStart =
	'`autoStart` is set in this file, so the file decides whether it starts at boot. Here it can only be Disabled.';
