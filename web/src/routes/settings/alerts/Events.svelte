<!-- What alerts: the thresholds, each with its fields, and the events a switch turns on, each
     kept as it changes. -->
<script lang="ts">
	import { setAlertEvents, type AlertEvents } from '#lib/api.ts';
	import { session } from '#lib/session.svelte.ts';
	import { settings } from '#lib/settings.svelte.ts';
	import NumberInput from '#lib/components/NumberInput.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import SettingList from '#lib/components/SettingList.svelte';
	import SettingRow from '#lib/components/SettingRow.svelte';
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
	type Key = 'cpu' | 'memory' | 'temp' | 'disk' | 'restarts';
	type Field = { name: 'above' | 'times' | 'minutes'; label: string; most: number };
	const above = (label: string, most = 100): Field => ({ name: 'above', label, most });
	const minutes: Field = { name: 'minutes', label: 'minutes', most: 999 };
	// Each threshold's fields, with their unit and highest value: the temperature's is its sensor's
	// limit, up to 100, and it shows only with a sensor to read.
	const thresholds = $derived<[Key, string, Field[]][]>([
		['cpu', 'CPU above', [above('% for'), minutes]],
		['memory', 'Memory above', [above('% for'), minutes]],
		[
			'temp',
			'Temperature above',
			[above('°C for', Math.min(100, Math.floor(tempLimit ?? 100))), minutes]
		],
		['disk', 'Disk space above', [above('%')]],
		['restarts', 'Container restarted', [{ name: 'times', label: 'times in', most: 999 }, minutes]]
	]);
</script>

{#snippet threshold(key: Key, label: string, fields: Field[])}
	{const t: ({ on: boolean } & { [name in Field['name']]?: number }) | undefined = $derived(
		events[key]
	)}
	<SettingRow>
		<Setting {label} control="before" error={errorOf(`${key}.on`)}>
			{#snippet children(id)}
				<Switch
					{id}
					checked={t?.on ?? false}
					disabled={settings.locked}
					onchange={(e) => t && save(`${key}.on`, { [key]: { ...t, on: e.currentTarget.checked } })}
				/>
			{/snippet}
		</Setting>
		{#each fields as f (f.name)}
			<Setting label={f.label} control="before" error={errorOf(`${key}.${f.name}`)}>
				{#snippet children(id)}
					<NumberInput
						{id}
						min={1}
						max={f.most}
						value={t?.[f.name] ?? 1}
						disabled={!t?.on || settings.locked}
						onchange={(n) => t && save(`${key}.${f.name}`, { [key]: { ...t, [f.name]: n } })}
					/>
				{/snippet}
			</Setting>
		{/each}
	</SettingRow>
{/snippet}

<div class="events">
	<SettingList columns={3}>
		{#each thresholds as [key, label, fields] (key)}
			{#if key !== 'temp' || temp || events.temp.on}
				{@render threshold(key, label, fields)}
			{/if}
		{/each}
		{#each toggles as [key, label] (key)}
			<SettingRow>
				<Setting {label} control="before" error={errorOf(key)}>
					{#snippet children(id)}
						<Switch
							{id}
							checked={!!events[key]}
							disabled={settings.locked}
							onchange={(e) => save(key, { [key]: e.currentTarget.checked })}
						/>
					{/snippet}
				</Setting>
			</SettingRow>
		{/each}
	</SettingList>
</div>
