// How the settings' file (`settings.yaml`, which the user edits too) is, from the page and the event
// stream: while it is not valid, or when the NixOS configuration sets them, the app does not change
// the settings.

import type { SettingsState } from './api.ts';

class Settings {
	/** Null until the server says. */
	state = $state.raw<SettingsState | null>(null);

	/** The NixOS configuration sets them. */
	managed = $derived(!!this.state?.managed);
	/** No setting can change: they are the configuration's, or the file is not valid. */
	locked = $derived(this.managed || !!this.state?.problem);
	/** Changes when the file changed the settings: what shows them reads them again. */
	version = $derived(this.state?.version ?? 0);
}

export const settings = new Settings();
