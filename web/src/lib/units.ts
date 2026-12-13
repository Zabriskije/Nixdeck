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

/** The container's name: its service's, without the engine before it and the .service after. */
export function displayName(u: Pick<Unit, 'name'>): string {
	return u.name.replace(/^(docker|podman)-/, '').replace(/\.service$/, '');
}
