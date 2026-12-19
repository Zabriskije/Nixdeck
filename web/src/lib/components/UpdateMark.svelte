<!-- A newer image for a container, or for a group's containers: the button that takes it, after
     asking. Nothing when there is none. -->
<script lang="ts">
	import { updateImage } from '#lib/api.ts';
	import { UpdateIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { displayName } from '#lib/units.ts';
	import { updateQuestion, updateTip } from '#lib/updates.ts';
	import Button from './Button.svelte';
	import Confirm from './Confirm.svelte';
	import Spinner from './Spinner.svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		units,
		name
	}: {
		/** The services: a container's, or a group's containers'. */
		units: string[];
		/** What the question names: the container, or the group. */
		name: string;
	} = $props();

	const states = $derived(
		units.flatMap((unit) => {
			const s = live.updates.units[unit];
			return s ? [{ ...s, name: displayName({ name: unit }), unit }] : [];
		})
	);
	const updating = $derived(states.some((s) => s.status === 'updating'));
	let refused = $state('');
	let asking = $state(false);

	async function take() {
		const errors = await Promise.all(
			states.filter((s) => s.status !== 'updating').map((s) => updateImage(s.unit))
		);
		const error = errors.find(Boolean);
		if (!error) return;
		refused = error;
		setTimeout(() => {
			if (refused === error) refused = '';
		}, 6000);
	}
</script>

{#if states.length}
	{@const failed = refused || states.find((s) => s.status === 'failed')?.error}
	<Tooltip text={updateTip(states, refused)}>
		<Button
			variant="ghost"
			size="small-square"
			class="update-mark"
			failed={Boolean(failed)}
			aria-label="Update"
			disabled={updating}
			onclick={() => (asking = true)}
		>
			{#if updating}<Spinner />{:else}<UpdateIcon />{/if}
		</Button>
	</Tooltip>
	<Confirm
		bind:open={asking}
		title={`Update \`${name}\`?`}
		text={updateQuestion(states, units.length > 1)}
		action="Update"
		onconfirm={take}
	/>
{/if}

<style>
	:global(.update-mark:not(.failed)) {
		color: var(--color-update);
	}
</style>
