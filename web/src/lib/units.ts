import type { Action, Health, Unit } from './api.ts';

/**
 * The color a service's state shows in: running, on the way, failed, or stopped. Its container's
 * health check, if it has one, tells more of a running one: unhealthy is as bad as failed.
 */
export function unitState(
	u: Pick<Unit, 'active'>,
	health?: Health
): 'good' | 'warn' | 'crit' | 'idle' {
	switch (u.active) {
		case 'active':
			return health?.status === 'unhealthy'
				? 'crit'
				: health?.status === 'starting'
					? 'warn'
					: 'good';
		case 'failed':
			return 'crit';
		case 'activating':
		case 'deactivating':
		case 'reloading':
		case 'refreshing':
			return 'warn';
		default:
			return 'idle';
	}
}

const stateNames: Record<string, string> = {
	active: 'Running',
	inactive: 'Stopped',
	failed: 'Failed',
	activating: 'Starting',
	deactivating: 'Stopping',
	reloading: 'Reloading',
	refreshing: 'Refreshing'
};

const healthNames = { starting: 'not healthy yet', unhealthy: 'unhealthy' };

/** The service's state in plain words, not systemd's, with its container's health when not healthy. */
export function stateName(u: Pick<Unit, 'active'>, health?: Health): string {
	const name = stateNames[u.active] ?? u.active.charAt(0).toUpperCase() + u.active.slice(1);
	return u.active === 'active' && health && health.status !== 'healthy'
		? `${name}, ${healthNames[health.status]}`
		: name;
}

/**
 * The containers by state in plain words, running first and Disabled last, each only when there
 * is one: "6 running (1 unhealthy), 1 failed, 1 disabled", or "All running". The running ones
 * whose health check is not passing are told among them, a check not passed yet as starting.
 */
export function tally(
	units: Pick<Unit, 'name' | 'active'>[],
	disabled: number,
	health: Record<string, Health> = {}
): string {
	const counts = new Map<string, number>([['running', 0]]);
	const unwell = new Map<string, number>();
	const add = (to: Map<string, number>, name: string) => to.set(name, (to.get(name) ?? 0) + 1);
	for (const u of units) {
		add(counts, stateName(u).toLowerCase());
		const status = u.active === 'active' ? health[u.name]?.status : undefined;
		if (status && status !== 'healthy') add(unwell, status);
	}
	if (disabled) counts.set('disabled', disabled);
	const list = (m: Map<string, number>, among = '') =>
		[...m]
			.filter(([, n]) => n)
			.map(([name, n]) => `${n} ${name}${name === 'running' ? among : ''}`)
			.join(', ');
	const among = unwell.size ? ` (${list(unwell)})` : '';
	if (counts.size === 1) return `All running${among}`;
	return list(counts, among);
}

/** The container's name: its service's, without the engine before it and the .service after. */
export function displayName(u: Pick<Unit, 'name'>): string {
	return u.name.replace(/^(docker|podman)-/, '').replace(/\.service$/, '');
}

/** The service's description when someone wrote one: not the one NixOS gives, `Container <name>`. */
export function ownDescription(u: Pick<Unit, 'name' | 'description'>): string | undefined {
	if (!u.description || u.description === `Container ${displayName(u)}`) return undefined;
	return u.description;
}

/**
 * A group's name, from its target, without `.target`. Also for a target named as compose2nix names
 * one: `docker-compose-<project>-root` is the project.
 */
export function groupName(target: string): string {
	return target.replace(/\.target$/, '').replace(/^(docker|podman)-compose-(.+)-root$/, '$2');
}

/**
 * The other containers an action on some reaches, as systemd does with what each needs
 * (`dependsOn`): a start starts what they need that is not running, a stop or restart stops or
 * restarts what needs them that is running. Services, in the order of all.
 */
export function reached(
	from: string[],
	action: Action,
	all: Iterable<Pick<Unit, 'name' | 'active' | 'needs'>>
): string[] {
	const units = [...all];
	const running = (u: Pick<Unit, 'active'>) => u.active === 'active' || u.active === 'activating';
	const next =
		action === 'start'
			? (n: string) => units.find((u) => u.name === n)?.needs ?? []
			: (n: string) => units.filter((u) => u.needs?.includes(n)).map((u) => u.name);
	const seen = new Set<string>();
	const walk = (n: string) => {
		for (const o of next(n)) {
			if (seen.has(o) || from.includes(o)) continue;
			seen.add(o);
			walk(o);
		}
	};
	from.forEach(walk);
	return units
		.filter((u) => seen.has(u.name) && running(u) === (action !== 'start'))
		.map((u) => u.name);
}

/** A group's state as one container's: running when all its containers are. */
export function groupActive(units: Pick<Unit, 'active'>[]): string {
	if (units.length && units.every((u) => u.active === 'active')) return 'active';
	if (units.some((u) => u.active === 'activating')) return 'activating';
	if (units.some((u) => u.active === 'failed')) return 'failed';
	return 'inactive';
}

/** Where a container's page is: under its name, or its service's when another has the same. */
export function detailPath(u: Pick<Unit, 'name'>, all: Iterable<Pick<Unit, 'name'>> = []): string {
	const name = displayName(u);
	const shared = [...all].some((o) => o.name !== u.name && displayName(o) === name);
	return `/containers/${encodeURIComponent(shared ? u.name : name)}`;
}

/** Where a group's page is: under its name, or its target's when a container has the same. */
export function groupPath(target: string, all: Iterable<Pick<Unit, 'name'>> = []): string {
	const name = groupName(target);
	const shared = [...all].some((u) => displayName(u) === name);
	return `/containers/${encodeURIComponent(shared ? target : name)}`;
}

/** The container a page's name stands for. */
export function unitAt<T extends Pick<Unit, 'name'>>(
	name: string,
	all: Iterable<T>
): T | undefined {
	const list = [...all];
	return list.find((u) => u.name === name) ?? list.find((u) => displayName(u) === name);
}
