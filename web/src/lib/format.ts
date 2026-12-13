// How numbers read on screen.

/** In place of a number there is not. */
export const none = '—';

/** Three digits: two decimals under 10, one under 100, none from 100. */
export function decimal(value: number): string {
	return value.toFixed(value >= 100 ? 0 : value >= 10 ? 1 : 2);
}

export function percent(value: number): string {
	return `${decimal(value)}%`;
}

/** A size in bytes, binary steps, with a short unit (KB, MB…). */
export function bytes(size: number): string {
	if (size < 100) return `${Math.round(size)} B`;
	const units = ['KB', 'MB', 'GB', 'TB'];
	let value = size / 1024;
	let i = 0;
	while (value >= 1000 && i < units.length - 1) {
		value /= 1024;
		i++;
	}
	return `${decimal(value)} ${units[i]}`;
}

/** A flow in bytes per second. */
export function rate(perSecond: number): string {
	return `${bytes(perSecond)}/s`;
}

/** How long, in the largest unit that fits: minutes, then hours, then days from 100 hours. */
export function duration(seconds: number): string {
	const [count, unit] =
		seconds < 3600
			? [Math.floor(seconds / 60), 'minute']
			: seconds < 360000
				? [Math.floor(seconds / 3600), 'hour']
				: [Math.floor(seconds / 86400), 'day'];
	return `${count} ${unit}${count === 1 ? '' : 's'}`;
}

/** The level a share in percent stands at, for its color. */
export function level(value: number): 'good' | 'warn' | 'crit' {
	return value >= 90 ? 'crit' : value >= 65 ? 'warn' : 'good';
}
