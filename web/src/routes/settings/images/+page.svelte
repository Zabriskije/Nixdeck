<script lang="ts">
	import { because, noAnswer } from '#lib/errors.ts';
	import { setUpdatesSchedule, updatesSchedule, type Daily, type Schedule } from '#lib/api.ts';
	import SettingList from '#lib/components/SettingList.svelte';
	import SettingRow from '#lib/components/SettingRow.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import TimeInput from '#lib/components/TimeInput.svelte';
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

{#snippet toggle(key: 'removeReplaced' | 'removeBuildCache', label: string)}
	<Setting {label} control="before" error={errorOf(key)}>
		{#snippet children(id)}
			<Switch
				{id}
				checked={schedule?.[key] ?? false}
				disabled={!schedule || settings.locked}
				onchange={(e) => save(key, { [key]: e.currentTarget.checked })}
			/>
		{/snippet}
	</Setting>
{/snippet}

{#snippet daily(key: 'update' | 'prune', label: string)}
	{const d: Daily | undefined = $derived(schedule?.[key])}
	<SettingRow>
		<Setting {label} control="before" error={errorOf(`${key}.on`)}>
			{#snippet children(id)}
				<Switch
					{id}
					checked={d?.on ?? false}
					disabled={!d || settings.locked}
					onchange={(e) => d && save(`${key}.on`, { [key]: { ...d, on: e.currentTarget.checked } })}
				/>
			{/snippet}
		</Setting>
		<Setting label="Time" control="alone" error={errorOf(`${key}.at`)}>
			{#snippet children(id)}
				<TimeInput
					{id}
					value={d?.at ?? ''}
					disabled={!d?.on || settings.locked}
					onchange={(at) => d && save(`${key}.at`, { [key]: { ...d, at } })}
				/>
			{/snippet}
		</Setting>
	</SettingRow>
{/snippet}

{#if !loaded}
	<Spinner placeholder />
{:else if !schedule}
	<p class="error-text">{because('Could not load the settings', noAnswer)}</p>
{:else}
	<Section title="General">
		{#snippet description()}<p>For both manual and automatic actions.</p>{/snippet}
		<SettingList>
			{@render toggle('removeReplaced', 'Delete old images after updating')}
			{@render toggle('removeBuildCache', 'Delete the build cache when cleaning up')}
		</SettingList>
	</Section>

	<hr />

	<Section title="Automatic">
		{#snippet description()}<p>Runs once a day, at the server's time.</p>{/snippet}
		<SettingList columns={2}>
			{@render daily('update', 'Update containers at')}
			{@render daily('prune', 'Delete unused images at')}
		</SettingList>
	</Section>
{/if}
