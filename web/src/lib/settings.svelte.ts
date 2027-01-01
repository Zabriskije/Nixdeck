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
	/** The tooltip of a button about the alerts that is off for it. */
	alertsManaged = $derived(
		this.managed ? 'Alerts are managed in `services.nixdeck.settings`' : undefined
	);
	/** Changes when the file changed the settings: what shows them reads them again. */
	version = $derived(this.state?.version ?? 0);
}

export const settings = new Settings();

/** What a `Locked` says of the settings the NixOS configuration sets. */
export const managedNote = {
	text: 'Managed in `services.nixdeck.settings`',
	more: 'While it is set, `settings.yaml` is ignored.'
};
