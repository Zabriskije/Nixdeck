// How numbers read on screen.

/** In place of a number there is not. */
export const none = '—';

/** The value formatted, or the dash when there is none. */
export function orNone(value: number | undefined, format: (v: number) => string): string {
	return value === undefined ? none : format(value);
}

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
			: seconds < 86400
				? [Math.floor(seconds / 3600), 'hour']
				: [Math.floor(seconds / 86400), 'day'];
	return `${count} ${unit}${count === 1 ? '' : 's'}`;
}

/** The level a share in percent stands at, for its color. */
export function level(value: number): 'good' | 'warn' | 'crit' {
	return value >= 90 ? 'crit' : value >= 65 ? 'warn' : 'good';
}

/** The day of a moment in the reader's language: today, yesterday, or its date, first letter capital. */
export function dayName(t: number, now: number, locale?: string): string {
	const day = (ms: number) => new Date(ms).toDateString();
	const yesterday = new Date(now);
	yesterday.setDate(yesterday.getDate() - 1);
	const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
	const name =
		day(t) === day(now)
			? relative.format(0, 'day')
			: day(t) === yesterday.toDateString()
				? relative.format(-1, 'day')
				: new Date(t).toLocaleDateString(locale, {
						weekday: 'short',
						month: 'short',
						day: 'numeric'
					});
	return name.charAt(0).toLocaleUpperCase(locale) + name.slice(1);
}

/** The minutes from midnight of a time of day, typed with or without its colon or its minutes (`4:30`,
 *  `0430`, `4`); undefined when it is none. */
export function minutesOf(time: string): number | undefined {
	const [, h, m = '0'] = /^(\d{1,2})(?::?(\d{2}))?$/.exec(time.trim()) ?? [];
	if (h === undefined || Number(h) > 23 || Number(m) > 59) return undefined;
	return Number(h) * 60 + Number(m);
}

/** The time of day (`04:30`) that many minutes from midnight. */
export function timeOf(minutes: number): string {
	const two = (n: number) => String(n).padStart(2, '0');
	return `${two(Math.floor(minutes / 60))}:${two(minutes % 60)}`;
}
