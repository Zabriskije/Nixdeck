<script lang="ts">
	import { setUpdatesSchedule, updatesSchedule, type Daily, type Schedule } from '#lib/api.ts';
	import Input from '#lib/components/Input.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import Setting from '../Setting.svelte';

	let schedule = $state<Schedule | null>(null);
	let error = $state<string | null>(null);
	// Which setting the error is about.
	let failed = $state('');
	let loaded = $state(false);
	// Drawn once here, so its switches show as they are, not turning on.
	updatesSchedule().then((s) => ((schedule = s), (loaded = true)));

	async function save(which: string, change: Partial<Schedule>) {
		if (!schedule) return;
		failed = which;
		const before = schedule;
		schedule = { ...schedule, ...change };
		error = await setUpdatesSchedule(schedule);
		if (error) schedule = before;
	}

	const errorOf = (which: string) => (failed === which ? error : null);
</script>

{#snippet daily(key: 'update' | 'prune', label: string)}
	{@const d: Daily | undefined = schedule?.[key]}
	<Setting {label} control="before" error={errorOf(`${key}.on`)}>
		{#snippet children(id)}
			<Switch
				{id}
				checked={d?.on ?? false}
				disabled={!d}
				onchange={(e) => d && save(`${key}.on`, { [key]: { ...d, on: e.currentTarget.checked } })}
			/>
		{/snippet}
	</Setting>
	<Setting label="At" control="after" error={errorOf(`${key}.at`)}>
		{#snippet children(id)}
			<Input
				{id}
				type="time"
				class="tabular"
				fit
				value={d?.at ?? ''}
				disabled={!d?.on}
				required
				onchange={(e) =>
					d &&
					e.currentTarget.value &&
					save(`${key}.at`, { [key]: { ...d, at: e.currentTarget.value } })}
			/>
		{/snippet}
	</Setting>
{/snippet}

{#if !loaded}
	<Spinner placeholder />
{:else if !schedule}
	<p class="error">Could not load the settings: the server did not answer.</p>
{:else}
	<h4>Updates</h4>
	<p>Updates every container once a day, at the time of the machine.</p>
	<div class="settings">
		<Setting
			label="Delete the old image after updating"
			control="before"
			error={errorOf('replaced')}
		>
			{#snippet children(id)}
				<Switch
					{id}
					checked={schedule?.removeReplaced ?? false}
					disabled={!schedule}
					onchange={(e) => save('replaced', { removeReplaced: e.currentTarget.checked })}
				/>
			{/snippet}
		</Setting>
		{@render daily('update', 'Update automatically')}
	</div>

	<hr />

	<h4>Clean up</h4>
	<p>Deletes the images no container uses, once a day. Waits for running updates to finish.</p>
	<div class="settings">
		{@render daily('prune', 'Clean up automatically')}
	</div>
{/if}

<style>
	h4 {
		margin: 0 0 0.25rem;
		font-size: 1.125rem;
		font-weight: 500;
	}

	p {
		color: var(--color-muted);
		font-size: 0.875rem;
		line-height: 1.625;
	}

	.error {
		color: var(--color-crit);
	}

	hr {
		margin: 2rem 0;
	}

	.settings {
		display: flex;
		flex-direction: column;
		gap: 1.5rem;
		margin-top: 1.5rem;
	}
</style>
