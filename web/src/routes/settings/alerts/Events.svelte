<!-- What alerts: the thresholds, each with its fields, and the events a switch turns on, each
     kept as it changes. -->
<script lang="ts">
	import { setAlertEvents, type AlertEvents, type Threshold } from '#lib/api.ts';
	import NumberInput from '#lib/components/NumberInput.svelte';
	import Switch from '#lib/components/Switch.svelte';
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

	const toggles: [keyof AlertEvents, string][] = [
		['failed', 'Container failed'],
		['unhealthy', 'Health check failed'],
		['updateFound', 'Update found'],
		['updateFailed', 'Update failed'],
		['signIn', 'New sign-in']
	];
	type Key = 'cpu' | 'memory' | 'temp' | 'disk';
	// Each threshold's unit and highest value: the temperature's is its sensor's limit, and it
	// shows only with a sensor to read.
	const thresholds = $derived<[Key, string, string, number][]>([
		['cpu', 'CPU above', '%', 100],
		['memory', 'Memory above', '%', 100],
		['temp', 'Temperature above', '°C', Math.floor(tempLimit ?? 100)],
		['disk', 'Disk space above', '%', 100]
	]);
</script>

{#snippet threshold(key: Key, label: string, unit: string, most: number)}
	{@const t: Threshold | undefined = events[key]}
	<div class="threshold">
		<Setting {label} control="before" error={errorOf(`${key}.on`)}>
			{#snippet children(id)}
				<Switch
					{id}
					checked={t?.on ?? false}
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
					disabled={!t?.on}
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
						disabled={!t?.on}
						onchange={(n) => t && save(`${key}.minutes`, { [key]: { ...t, minutes: n } })}
					/>
				{/snippet}
			</Setting>
		{/if}
	</div>
{/snippet}

<div class="events-box">
	<div class="events">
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
							onchange={(e) => save(key, { [key]: e.currentTarget.checked })}
						/>
					{/snippet}
				</Setting>
			</div>
		{/each}
	</div>
</div>

<style>
	/* One grid, every row as tall as a field: the thresholds' fields in columns, under one
	   another, and a switch alone across them, its row as tall. */
	.events {
		display: grid;
		grid-template-columns: repeat(3, max-content);
		grid-auto-rows: minmax(var(--control-height), auto);
		align-items: center;
		gap: var(--space-2) var(--space-6);
		/* The last row ends at its switch, so the card's room below is the card's. */
		margin-bottom: calc(-1 * (var(--control-height) - var(--switch-height)) / 2);
	}

	.toggle {
		grid-column: 1 / -1;
	}

	.threshold {
		display: contents;
	}

	.events-box {
		container-type: inline-size;
	}

	/* Narrower than the grid with its longest name: each threshold's switch alone, its fields under
	   it, and each on its own line when they do not fit on one; every line as tall as a field, apart
	   as the grid's rows, so the switches stay where they were. */
	@container (width < 32rem) {
		.events {
			grid-template-columns: 1fr;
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
