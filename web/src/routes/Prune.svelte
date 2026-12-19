<!-- Deletes the images no container needs, after naming them: those of the containers declared
     stay, even stopped, as their next start needs them. -->
<script lang="ts">
	import { prunable, prune, type Prunable } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Confirm from '#lib/components/Confirm.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { PruneIcon } from '#lib/icons.ts';
	import { pruneText } from '#lib/updates.ts';

	let asking = $state(false);
	/** Listing the images, or deleting them. */
	let working = false;
	/** Working long enough to notice: the button spins. */
	let busy = $state(false);
	let refused = $state('');
	/** The images to delete; a string when listing them failed. */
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
		refused = (await wait(prune(list.map((p) => p.id)))) ?? '';
	}
</script>

<Tooltip text={refused ? `Clean up failed: ${refused}` : 'Clean up images'}>
	<Button
		size="square"
		aria-label="Clean up images"
		failed={Boolean(refused)}
		disabled={busy}
		onclick={ask}
	>
		{#if busy}<Spinner />{:else}<PruneIcon />{/if}
	</Button>
</Tooltip>
<Confirm
	bind:open={asking}
	title="Clean up images?"
	text={pruneText(list)}
	action="Delete"
	ready={typeof list === 'object' && list.length > 0}
	onconfirm={confirm}
/>
