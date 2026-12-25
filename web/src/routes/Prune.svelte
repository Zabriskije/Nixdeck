<!-- Deletes the images no container needs, after naming them: those of the containers declared
     stay, even stopped, as their next start needs them. The build cache too, when the settings say. -->
<script lang="ts">
	import { prunable, prune, type Prunable } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { PruneIcon } from '#lib/icons.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import { pruneText } from '#lib/updates.ts';

	let asking = $state(false);
	/** Listing the images, or deleting them. */
	let working = false;
	/** Working long enough to notice: the button spins. */
	let busy = $state(false);
	/** What to delete; a string when listing them failed. */
	let list = $state<Prunable[] | string>([]);

	/** Waits for work, the button spinning only once the wait is long enough to notice. */
	async function wait<T>(work: Promise<T>): Promise<T> {
		working = true;
		const slow = setTimeout(() => (busy = true), 300);
		try {
			return await work;
		} finally {
			clearTimeout(slow);
			working = busy = false;
		}
	}

	// The question comes with the list.
	async function ask() {
		if (working) return;
		list = await wait(prunable());
		asking = true;
	}

	async function confirm() {
		if (typeof list !== 'object') return;
		const refused = await wait(prune(list.map((p) => p.id)));
		if (!refused) return;
		toasts.say({
			key: 'prune',
			kind: 'error',
			icon: PruneIcon,
			text: refused
		});
	}
</script>

<Tooltip text="Clean up images">
	<Button size="square" aria-label="Clean up images" disabled={busy} onclick={ask}>
		{#if busy}<Spinner />{:else}<PruneIcon />{/if}
	</Button>
</Tooltip>
<Dialog
	bind:open={asking}
	title="Clean up images?"
	text={pruneText(list)}
	action="Delete"
	ready={typeof list === 'object' && list.length > 0}
	onconfirm={confirm}
/>
