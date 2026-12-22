// How the settings' file (`settings.yaml`, which the user edits too) is, from the page and the event
// stream: while it is not valid, the app does not change the settings.

import type { SettingsState } from './api.ts';

class Settings {
	/** Null until the server says. */
	state = $state.raw<SettingsState | null>(null);

	/** The file is not valid: no setting can change. */
	broken = $derived(!!this.state?.problem);
	/** Changes when the file changed the settings: what shows them reads them again. */
	version = $derived(this.state?.version ?? 0);
}

export const settings = new Settings();
