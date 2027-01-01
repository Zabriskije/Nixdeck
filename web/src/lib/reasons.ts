// Why the app may not change a file's state, and what else is wrong, as the user reads it: names
// between backticks, shown as code (CodeText).
import type { Dependent, EngineProblem, Health, Unmanaged } from './api.ts';
import { displayName } from './units.ts';

/** A notice under a title card's facts: warn for a problem, file for something to fix in the file,
 *  info for something only to know. */
export type CardNotice = { text: string; tone: 'warn' | 'file' | 'info' };

const code = (name: string) => `\`${name}\``;

export const outside = 'Not managed by Nixdeck: declared outside the stacks folder.';

export function unmanaged(u: Unmanaged): string {
	const container = code(u.container ?? '');
	switch (u.reason) {
		case 'conditional':
			return `Uses ${code(u.mk ?? 'mkIf')}, so Nixdeck can't tell which containers it declares. Declare them without it.`;
		case 'shared':
			return `${container} is also declared ${u.file ? `in ${code(u.file)}` : 'outside the stacks folder'}: rename one, or remove it from a file.`;
		case 'dependsOutside': {
			const needs = code(u.needs ?? '');
			return u.file
				? `${container} needs ${needs}, in ${code(u.file)}: put them in one file, as a group.`
				: `${container} needs ${needs}, declared outside the stacks folder: move ${needs} into this file.`;
		}
		case 'groups':
			return 'Has more than one group (target): move each to its own file.';
		case 'notInGroup':
			return `${container} is not part of the group ${code(u.group ?? '')}: add it to the group, or move it to its own file.`;
		case 'noGroup':
			return 'Has several containers but no group: add a target, or move each to its own file.';
	}
}

export function neededBy(dependents: Dependent[], deleting = false): string {
	const names = dependents.map(
		(d) => `${code(d.name)} (${d.file ? code(d.file) : 'outside the stacks folder'})`
	);
	return `Needed by ${names.join(', ')}: ${deleting ? 'deleting it' : 'disabling it'} would break the rebuild.`;
}

/** Why only Disabled may be chosen for a file that sets `autoStart` itself. */
export const ownStart =
	'`autoStart` is set in this file, so the file decides whether it starts at boot. Here it can only be Disabled.';

const engineNames = { docker: 'Docker', podman: 'Podman' };

export function engineProblem(p: EngineProblem): string {
	const engine = code(engineNames[p.engine]);
	const name = p.user ? `${code(p.user)}'s ${engine}` : engine;
	switch (p.why) {
		case 'denied':
			if (p.user)
				return `${name} denied access to Nixdeck (${code(p.socket)}): run ${code(`systemctl restart nixdeck-podman-${p.user}.socket`)}.`;
			return `${name} denied access to Nixdeck (${code(p.socket)}): add Nixdeck's user to the ${code(p.engine)} group.`;
		case 'stopped':
			return `${name} is not running, so the containers' usage is missing.`;
		case 'failed':
			return `${name} did not answer (${code(p.error ?? '')}), so the containers' usage is missing.`;
	}
}

/** The engines that did not answer; with units, only those running them (by service name). */
export const enginesOf = (problems: EngineProblem[] = [], units?: string[]): EngineProblem[] =>
	problems.filter((p) => !units || units.some((u) => p.units.includes(u)));

/** What the engines that did not answer leave out; with units, only for theirs. */
export function enginesNotice(
	problems?: EngineProblem[],
	units?: string[]
): CardNotice | undefined {
	const theirs = enginesOf(problems, units);
	return theirs.length ? { text: theirs.map(engineProblem).join(' '), tone: 'warn' } : undefined;
}

/**
 * What the latest health check of each unhealthy container among units printed, one notice each:
 * named when there are more units (a group's), as they come.
 */
export function healthNotices(health: Record<string, Health> = {}, units: string[]): CardNotice[] {
	return units
		.filter((u) => health[u]?.status === 'unhealthy')
		.map((u) => {
			const said = health[u].output || 'its last check printed nothing.';
			const who = units.length > 1 ? `${code(displayName({ name: u }))} is unhealthy` : 'Unhealthy';
			return { text: `${who}: ${said}`, tone: 'warn' };
		});
}
