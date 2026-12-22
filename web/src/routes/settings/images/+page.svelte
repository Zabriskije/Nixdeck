<script lang="ts">
	import { because, noAnswer } from '#lib/errors.ts';
	import { setUpdatesSchedule, updatesSchedule, type Daily, type Schedule } from '#lib/api.ts';
	import Input from '#lib/components/Input.svelte';
	import SettingList from '#lib/components/SettingList.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { settings } from '#lib/settings.svelte.ts';
	import Section from '../Section.svelte';
	import Setting from '../Setting.svelte';

	let schedule = $state<Schedule | null>(null);
	let error = $state<string | null>(null);
	// Which setting the error is about.
	let failed = $state('');
	let loaded = $state(false);
	// Drawn once here, so its switches show as they are, not turning on.
	async function load() {
		schedule = await updatesSchedule();
		loaded = true;
	}
	// Again when the settings' file changes.
	$effect(() => {
		void settings.version;
		load();
	});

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
	{const d: Daily | undefined = $derived(schedule?.[key])}
	<Setting {label} control="before" error={errorOf(`${key}.on`)}>
		{#snippet children(id)}
			<Switch
				{id}
				checked={d?.on ?? false}
				disabled={!d || settings.broken}
				onchange={(e) => d && save(`${key}.on`, { [key]: { ...d, on: e.currentTarget.checked } })}
			/>
		{/snippet}
	</Setting>
	<Setting label="At" control="after" error={errorOf(`${key}.at`)}>
		{#snippet children(id)}
			<Input
				{id}
				type="time"
				fit
				value={d?.at ?? ''}
				disabled={!d?.on || settings.broken}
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
	<p class="error-text">{because('Could not load the settings', noAnswer)}</p>
{:else}
	<Section title="Updates">
		{#snippet description()}<p>
				Updates every container once a day, at the time of the machine.
			</p>{/snippet}
		<SettingList>
			<Setting
				label="Delete the old image after updating"
				control="before"
				error={errorOf('replaced')}
			>
				{#snippet children(id)}
					<Switch
						{id}
						checked={schedule?.removeReplaced ?? false}
						disabled={!schedule || settings.broken}
						onchange={(e) => save('replaced', { removeReplaced: e.currentTarget.checked })}
					/>
				{/snippet}
			</Setting>
			{@render daily('update', 'Update automatically')}
		</SettingList>
	</Section>

	<hr />

	<Section title="Clean up">
		{#snippet description()}
			<p>Deletes the images no container uses, once a day. Waits for running updates to finish.</p>
		{/snippet}
		<SettingList>{@render daily('prune', 'Clean up automatically')}</SettingList>
	</Section>
{/if}
