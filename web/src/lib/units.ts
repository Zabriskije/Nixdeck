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

/** The name as people say it: without the .service every one of them has. */
export function displayName(u: Unit): string {
	return u.name.replace(/\.service$/, '');
}
