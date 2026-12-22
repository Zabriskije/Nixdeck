<!-- What alerts: the thresholds, each with its fields, and the events a switch turns on, each
     kept as it changes. -->
<script lang="ts">
	import { setAlertEvents, type AlertEvents, type Threshold } from '#lib/api.ts';
	import { session } from '#lib/session.svelte.ts';
	import { settings } from '#lib/settings.svelte.ts';
	import NumberInput from '#lib/components/NumberInput.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import SettingList from '#lib/components/SettingList.svelte';
	import Setting from '../Setting.svelte';

	let {
		events = $bindable(),
		temp,
		tempLimit
	}: {
		events: AlertEvents;
		/** The machine reads a temperature. */
		temp: boolean;
		/** Its sensor's limit, when it says one. */
		tempLimit?: number;
	} = $props();

	let error = $state<string | null>(null);
	// Which event the error is about.
	let failed = $state('');
	async function save(which: string, change: Partial<AlertEvents>) {
		failed = which;
		const before = events;
		events = { ...events, ...change };
		error = await setAlertEvents(events);
		if (error) events = before;
	}
	const errorOf = (which: string) => (failed === which ? error : null);

	// A sign-in is seen only with the app's own password.
	const toggles: [keyof AlertEvents, string][] = [
		['failed', 'Container failed'],
		['unhealthy', 'Health check failed'],
		['updateFound', 'Update found'],
		['updateFailed', 'Update failed'],
		...(session.password ? [['signIn', 'New sign-in'] as [keyof AlertEvents, string]] : [])
	];
	type Key = 'cpu' | 'memory' | 'temp' | 'disk';
	// Each threshold's unit and highest value: the temperature's is its sensor's limit, up to 100, and
	// it shows only with a sensor to read.
	const thresholds = $derived<[Key, string, string, number][]>([
		['cpu', 'CPU above', '%', 100],
		['memory', 'Memory above', '%', 100],
		['temp', 'Temperature above', '°C', Math.min(100, Math.floor(tempLimit ?? 100))],
		['disk', 'Disk space above', '%', 100]
	]);
</script>

{#snippet threshold(key: Key, label: string, unit: string, most: number)}
	{const t: Threshold | undefined = $derived(events[key])}
	<div class="threshold">
		<Setting {label} control="before" error={errorOf(`${key}.on`)}>
			{#snippet children(id)}
				<Switch
					{id}
					checked={t?.on ?? false}
					disabled={settings.broken}
					onchange={(e) => t && save(`${key}.on`, { [key]: { ...t, on: e.currentTarget.checked } })}
				/>
			{/snippet}
		</Setting>
		<Setting label={unit} control="before" error={errorOf(`${key}.above`)}>
			{#snippet children(id)}
				<NumberInput
					{id}
					min={1}
					max={most}
					value={t?.above ?? 1}
					disabled={!t?.on || settings.broken}
					onchange={(n) => t && save(`${key}.above`, { [key]: { ...t, above: n } })}
				/>
			{/snippet}
		</Setting>
		{#if key !== 'disk'}
			<Setting label="minutes" control="before" error={errorOf(`${key}.minutes`)}>
				{#snippet children(id)}
					<NumberInput
						{id}
						min={1}
						max={999}
						value={t?.minutes ?? 1}
						disabled={!t?.on || settings.broken}
						onchange={(n) => t && save(`${key}.minutes`, { [key]: { ...t, minutes: n } })}
					/>
				{/snippet}
			</Setting>
		{/if}
	</div>
{/snippet}

<div class="events-box">
	<div class="events">
		<SettingList>
			{#each thresholds as [key, label, unit, most] (key)}
				{#if key !== 'temp' || temp || events.temp.on}
					{@render threshold(key, label, unit, most)}
				{/if}
			{/each}
			{#each toggles as [key, label] (key)}
				<div class="toggle">
					<Setting {label} control="before" error={errorOf(key)}>
						{#snippet children(id)}
							<Switch
								{id}
								checked={!!events[key]}
								disabled={settings.broken}
								onchange={(e) => save(key, { [key]: e.currentTarget.checked })}
							/>
						{/snippet}
					</Setting>
				</div>
			{/each}
		</SettingList>
	</div>
</div>

<style>
	/* The thresholds' fields in columns, under one another, and a switch alone across them. */
	.events {
		--setting-columns: repeat(3, max-content);
	}

	.events-box {
		container-type: inline-size;
	}

	.toggle {
		grid-column: 1 / -1;
	}

	.threshold {
		display: contents;
	}

	/* Narrower than the grid with its longest name: each threshold's switch alone, its fields under
	   it, and each on its own line when they do not fit on one; every line as tall as a field, apart
	   as the list's rows, so the switches stay where they were. */
	@container (width < 32rem) {
		.events {
			--setting-columns: minmax(0, 1fr);
		}

		.threshold {
			display: flex;
			flex-wrap: wrap;
			gap: var(--space-2) var(--space-6);

			/* Alone on its line (a setting's widest is less), centered in a field's height. */
			& > :global(:first-child) {
				flex-basis: 100%;
				justify-content: center;
				max-width: none;
				min-height: var(--control-height);
			}
		}
	}
</style>
