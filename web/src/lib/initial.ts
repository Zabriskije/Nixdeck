// What the server put in the page (the script #initial), so the first view needs no request.
// Each part is taken once: later the front end asks, as the data may have changed. The dev server
// sends the page without it, and then every part is asked for.

import type {
	ContainersShown,
	Point,
	Sample,
	SettingsState,
	SystemInfo,
	Unit,
	Updates
} from './api.ts';
import type { Auth } from './session.svelte.ts';

type Initial = {
	session: { auth: Auth; setup: boolean; signedIn: boolean; user?: string; logout?: string };
	units?: Unit[];
	system?: SystemInfo;
	history?: Point[];
	stats?: Sample;
	updates?: Updates;
	/** There, maybe empty, when the app has alerts. */
	muted?: string[];
	settings?: SettingsState;
	containers?: ContainersShown;
};

const data: Partial<Initial> = read();

function read(): Partial<Initial> {
	try {
		return JSON.parse(document.getElementById('initial')?.textContent ?? '{}') ?? {};
	} catch {
		return {};
	}
}

/** The part key of the page's data, the first time; then undefined. */
export function take<K extends keyof Initial>(key: K): Initial[K] | undefined {
	const value = data[key];
	delete data[key];
	return value;
}
