<!-- A newer image for a container, or for a group's containers: the button that takes it, after
     asking. Nothing when there is none. -->
<script lang="ts">
	import { because } from '#lib/errors.ts';
	import { updateImage } from '#lib/api.ts';
	import { UpdateIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import { displayName } from '#lib/units.ts';
	import { updateQuestion } from '#lib/updates.ts';
	import Button from './Button.svelte';
	import Dialog from './Dialog.svelte';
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
	let asking = $state(false);

	async function take() {
		await Promise.all(
			states
				.filter((s) => s.status !== 'updating')
				.map(async (s) => {
					const error = await updateImage(s.unit);
					if (!error) return;
					toasts.say({
						key: `update:${s.unit}`,
						kind: 'error',
						icon: UpdateIcon,
						text: because(`Could not update \`${s.name}\``, error)
					});
				})
		);
	}
</script>

{#if states.length}
	<Tooltip text="Update available">
		<Button
			variant="ghost"
			size="small-square"
			class="update-mark"
			failed={states.some((s) => s.status === 'failed')}
			aria-label="Update"
			disabled={updating}
			onclick={() => (asking = true)}
		>
			{#if updating}<Spinner />{:else}<UpdateIcon />{/if}
		</Button>
	</Tooltip>
	<Dialog
		bind:open={asking}
		title={`Update \`${name}\`?`}
		text={updateQuestion(states, units.length > 1)}
		action="Update"
		onconfirm={take}
	/>
{/if}

<style>
	:global(.update-mark:not(.failed) > .icon) {
		color: var(--color-update);
	}
</style>
