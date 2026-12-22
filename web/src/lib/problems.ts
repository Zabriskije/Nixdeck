// What is wrong with the settings' file, as toasts: names between backticks, shown as code.
import type { SettingsState } from './api.ts';
import { because } from './errors.ts';
import { AlertsOnIcon } from './icons.ts';
import type { Toast } from './toasts.svelte.ts';

/** The file is not valid: where, why, and which settings hold meanwhile. */
export function fileToasts(state: SettingsState | null): Toast[] {
	const problem = state?.problem;
	if (!problem) return [];
	const line = problem.line ? `, line ${problem.line}` : '';
	const used = state.defaults ? 'the defaults' : 'the last valid settings';
	return [
		{
			key: 'settings-file',
			kind: 'error',
			text: `\`settings.yaml\`${line}: ${problem.text}. Using ${used}.`
		}
	];
}

/** The channels that cannot send for their secret. */
export function channelToasts(state: SettingsState | null): Toast[] {
	return (state?.channels ?? []).map((c) => ({
		key: `channel-secret:${c.channel}`,
		kind: 'error',
		icon: AlertsOnIcon,
		text: `\`${c.channel}\` cannot send alerts: ${c.text}.`
	}));
}

/** An alert a channel could not send: a test's, or one sent while no one looked. */
export function failedToast(c: { id: string; name: string }, error: string): Toast {
	return {
		key: `alert-failed:${c.id}`,
		kind: 'error',
		text: because(`Could not send an alert to \`${c.name}\``, error)
	};
}
