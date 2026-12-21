<script lang="ts">
	import {
		alerts,
		deleteChannel,
		setAlertEvents,
		testChannel,
		type AlertChannel,
		type AlertEvents,
		type Alerts,
		type Threshold
	} from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Menu from '#lib/components/Menu.svelte';
	import MenuItem from '#lib/components/MenuItem.svelte';
	import NumberInput from '#lib/components/NumberInput.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import {
		AddIcon,
		DeleteIcon,
		DoneIcon,
		EditIcon,
		LockIcon,
		MenuIcon,
		TestIcon
	} from '#lib/icons.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import Setting from '../Setting.svelte';
	import ChannelDialog from './ChannelDialog.svelte';

	let settings = $state<Alerts | null>(null);
	let loaded = $state(false);
	async function load() {
		settings = await alerts();
		loaded = true;
	}
	load();

	// The dialog's channel: null adds one.
	let editing = $state<AlertChannel | null>(null);
	let dialogOpen = $state(false);
	function edit(c: AlertChannel | null) {
		editing = c;
		dialogOpen = true;
	}
	const others = $derived(
		(settings?.channels ?? []).filter((c) => c.id !== editing?.id).map((c) => c.name)
	);

	let deleting = $state<AlertChannel | null>(null);
	let asking = $state(false);
	async function remove() {
		if (!deleting) return;
		const problem = await deleteChannel(deleting.id);
		if (problem)
			toasts.say({
				key: `delete-channel-${deleting.id}`,
				kind: 'error',
				text: `Could not delete \`${deleting.name}\`: ${problem.error}.`
			});
		load();
	}

	// The channels being tested, and those that just were.
	let testing = $state(new Set<string>());
	let sent = $state(new Set<string>());
	async function test(c: AlertChannel) {
		testing = new Set([...testing, c.id]);
		const problem = await testChannel({ id: c.id });
		testing = new Set([...testing].filter((id) => id !== c.id));
		// A failure shows on its row, from the list.
		if (!problem) {
			sent = new Set([...sent, c.id]);
			setTimeout(() => (sent = new Set([...sent].filter((id) => id !== c.id))), 2000);
		}
		load();
	}

	let error = $state<string | null>(null);
	// Which event the error is about.
	let failed = $state('');
	async function save(which: string, change: Partial<AlertEvents>) {
		if (!settings) return;
		failed = which;
		const before = settings.events;
		settings.events = { ...settings.events, ...change };
		error = await setAlertEvents(settings.events);
		if (error) settings.events = before;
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
		['temp', 'Temperature above', '°C', Math.floor(settings?.tempLimit ?? 100)],
		['disk', 'Disk space above', '%', 100]
	]);
</script>

{#snippet threshold(key: Key, label: string, unit: string, most: number)}
	{@const t: Threshold | undefined = settings?.events[key]}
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

{#snippet noChannels()}No channels yet: add one to receive alerts.{/snippet}

{#if !loaded}
	<Spinner placeholder />
{:else if !settings}
	<p class="error">Could not load the settings: the server did not answer.</p>
{:else}
	<section>
		<CardHead title="Channels" level={4}>
			<Button onclick={() => edit(null)} label="Add channel"><AddIcon /></Button>
		</CardHead>

		<Table class="channels" empty={settings.channels.length ? undefined : noChannels}>
			<thead>
				<tr>
					<th>Name</th>
					<th>Service</th>
					<th>Destination</th>
					<th><span class="sr-only">Actions</span></th>
				</tr>
			</thead>
			<tbody>
				{#each settings.channels as c (c.id)}
					<tr>
						<td class="name">
							{c.name}
							{#if c.error}<p class="row-error">Last alert failed: {c.error}</p>{/if}
						</td>
						<td>{c.label}</td>
						<td class="destination">{c.destination}</td>
						<td class="actions">
							<Tooltip text="Test">
								<Button
									variant="ghost"
									size="small-square"
									aria-label="Test {c.name}"
									disabled={testing.has(c.id)}
									onclick={() => test(c)}
								>
									{#if testing.has(c.id)}<Spinner />{:else if sent.has(c.id)}<DoneIcon
										/>{:else}<TestIcon />{/if}
								</Button>
							</Tooltip>
							{#if c.declared}
								<Tooltip text="Managed in the NixOS configuration">
									<span class="locked" role="img" aria-label="Managed in the NixOS configuration"
										><LockIcon /></span
									>
								</Tooltip>
							{:else}
								<Menu label="Open menu for {c.name}">
									{#snippet trigger()}<MenuIcon />{/snippet}
									<MenuItem icon={EditIcon} onclick={() => edit(c)}>Edit</MenuItem>
									<MenuItem icon={DeleteIcon} onclick={() => ((deleting = c), (asking = true))}
										>Delete</MenuItem
									>
								</Menu>
							{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</Table>
	</section>

	<hr />

	<section>
		<h4>Events</h4>
		<div class="events-box">
			<div class="events">
				{#each thresholds as [key, label, unit, most] (key)}
					{#if key !== 'temp' || settings.temp || settings.events.temp.on}
						{@render threshold(key, label, unit, most)}
					{/if}
				{/each}
				{#each toggles as [key, label] (key)}
					<div class="toggle">
						<Setting {label} control="before" error={errorOf(key)}>
							{#snippet children(id)}
								<Switch
									{id}
									checked={!!settings?.events[key]}
									onchange={(e) => save(key, { [key]: e.currentTarget.checked })}
								/>
							{/snippet}
						</Setting>
					</div>
				{/each}
			</div>
		</div>
	</section>

	{#if dialogOpen}
		<ChannelDialog
			bind:open={dialogOpen}
			services={settings.services}
			channel={editing}
			names={others}
			onsaved={load}
		/>
	{/if}
	<Dialog
		bind:open={asking}
		title={`Delete \`${deleting?.name ?? ''}\`?`}
		text="You won't receive any more alerts from this channel."
		action="Delete"
		onconfirm={remove}
	/>
{/if}

<style>
	p {
		color: var(--color-muted);
		font-size: 0.875rem;
		line-height: 1.625;
	}

	.error {
		color: var(--color-crit);
	}

	/* One grid, every row as tall as a field: the thresholds' fields in columns, under one
	   another, and a switch alone across them, its row as tall. */
	.events {
		display: grid;
		grid-template-columns: repeat(3, max-content);
		grid-auto-rows: minmax(var(--control-height), auto);
		align-items: center;
		gap: 0.5rem 1.5rem;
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
			gap: 0.5rem 1.5rem;

			/* Alone on its line (a setting's widest is less), centered in a field's height. */
			& > :global(:first-child) {
				flex-basis: 100%;
				justify-content: center;
				max-width: none;
				min-height: var(--control-height);
			}
		}
	}

	th,
	td {
		padding: 0 1rem;

		&:first-child {
			padding-inline-start: 1.25rem;
		}
	}

	td {
		height: 3.25rem;
		white-space: nowrap;
	}

	.name {
		font-weight: 500;
		white-space: normal;
	}

	.row-error {
		color: var(--color-crit);
		font-size: 0.75rem;
		font-weight: 400;
		line-height: 1.4;
		overflow-wrap: anywhere;
	}

	.destination {
		color: var(--color-muted);
	}

	.actions {
		width: 1%;
		padding-inline-end: 0.75rem;
		text-align: end;

		& > :global(*) {
			vertical-align: middle;
		}
	}

	.locked {
		display: inline-flex;
		justify-content: center;
		align-items: center;
		width: 2.25rem;
		color: var(--color-muted);
		font-size: 1rem;
	}
</style>
