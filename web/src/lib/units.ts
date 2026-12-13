import type { Unit } from './api.ts';

/** The color a service's state shows in: running, on the way, failed, or stopped. */
export function unitState(u: Unit): 'good' | 'warn' | 'crit' | 'idle' {
	switch (u.active) {
		case 'active':
			return 'good';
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

/**
 * The color a container is drawn in on the charts: the same for each name while the set of names
 * stays the same, and as far as possible from its neighbors.
 */
export function unitColor(name: string, names: string[]): string {
	const i = names.toSorted().indexOf(name);
	// The golden angle spreads any number of hues around the circle.
	return `oklch(68% 0.14 ${(262 + Math.max(0, i) * 137.508) % 360})`;
}

/** The container's name: its service's, without the engine before it and the .service after. */
export function displayName(u: Pick<Unit, 'name'>): string {
	return u.name.replace(/^(docker|podman)-/, '').replace(/\.service$/, '');
}
