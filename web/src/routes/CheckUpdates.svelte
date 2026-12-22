<!-- Checks every container's image for a newer one now, beside the automatic checks. -->
<script lang="ts">
	import { because } from '#lib/errors.ts';
	import { checkUpdates } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { CheckUpdatesIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';

	/**
	 * The last check's end when this one was asked for: the spinner holds until the server's
	 * check is through, not only until it answers the request, so it never goes and comes back.
	 */
	let asked = $state<{ checked?: string }>();
	const checking = $derived(
		live.updates.checking || (asked !== undefined && live.updates.checked === asked.checked)
	);

	async function check() {
		asked = { checked: live.updates.checked };
		const refused = await checkUpdates();
		if (!refused) return;
		asked = undefined;
		toasts.say({
			key: 'check',
			kind: 'error',
			icon: CheckUpdatesIcon,
			text: because('Could not check for updates', refused)
		});
	}
</script>

<Tooltip text="Check for updates">
	<Button
		size="square"
		aria-label="Check for updates"
		warned={!checking && Boolean(live.updates.unchecked?.length)}
		disabled={checking}
		onclick={check}
	>
		{#if checking}<Spinner />{:else}<CheckUpdatesIcon />{/if}
	</Button>
</Tooltip>
