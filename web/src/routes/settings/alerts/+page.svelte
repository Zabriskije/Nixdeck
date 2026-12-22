<script lang="ts">
	import { because, noAnswer } from '#lib/errors.ts';
	import { alerts, deleteChannel, testChannel, type AlertChannel, type Alerts } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Menu from '#lib/components/Menu.svelte';
	import MenuItem from '#lib/components/MenuItem.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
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
	import { live } from '#lib/live.svelte.ts';
	import { failedToast } from '#lib/problems.ts';
	import { settings as file } from '#lib/settings.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import Section from '../Section.svelte';
	import ChannelDialog from './ChannelDialog.svelte';
	import Events from './Events.svelte';

	let settings = $state<Alerts | null>(null);
	let loaded = $state(false);
	async function load() {
		settings = await alerts();
		loaded = true;
	}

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
	// Again when the settings' file changes or an alert fails, but not under an open dialog.
	$effect(() => {
		void [file.version, live.failedAlerts];
		if (!dialogOpen && !asking) load();
	});
	async function remove() {
		if (!deleting) return;
		const problem = await deleteChannel(deleting.id);
		if (problem)
			toasts.say({
				key: `delete-channel-${deleting.id}`,
				kind: 'error',
				text: because(`Could not delete \`${deleting.name}\``, problem.error)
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
		if (problem) {
			toasts.say(failedToast(c, problem.error));
		} else {
			toasts.close(`alert-failed:${c.id}`);
			sent = new Set([...sent, c.id]);
			setTimeout(() => (sent = new Set([...sent].filter((id) => id !== c.id))), 2000);
		}
		load();
	}
</script>

{#snippet noChannels()}No channels yet: add one to receive alerts.{/snippet}

{#if !loaded}
	<Spinner placeholder />
{:else if !settings}
	<p class="error-text">{because('Could not load the settings', noAnswer)}</p>
{:else}
	<Section title="Channels">
		{#snippet actions()}
			<Button onclick={() => edit(null)} disabled={file.broken} label="Add channel">
				<AddIcon />
			</Button>
		{/snippet}
		{#snippet description()}<p>Choose your preferred services to send alerts to.</p>{/snippet}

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
						<td>
							<span class="name">
								{c.name}
								{#if c.error}<Notice tone="warn" text={`Last alert failed: ${c.error}`} />{/if}
							</span>
						</td>
						<td>{c.label}</td>
						<td class="description">{c.destination}</td>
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
									<span
										class="action-icon"
										role="img"
										aria-label="Managed in the NixOS configuration"
									>
										<LockIcon />
									</span>
								</Tooltip>
							{:else}
								<Menu label="Open menu for {c.name}">
									{#snippet trigger()}<MenuIcon />{/snippet}
									<MenuItem icon={EditIcon} disabled={file.broken} onclick={() => edit(c)}>
										Edit
									</MenuItem>
									<MenuItem
										icon={DeleteIcon}
										disabled={file.broken}
										onclick={() => ((deleting = c), (asking = true))}
									>
										Delete
									</MenuItem>
								</Menu>
							{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</Table>
	</Section>

	<hr />

	<Section title="Events">
		{#snippet description()}<p>What kinds of alerts are sent.</p>{/snippet}
		<Events bind:events={settings.events} temp={settings.temp} tempLimit={settings.tempLimit} />
	</Section>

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
		text="You won't receive alerts on this channel anymore."
		action="Delete"
		onconfirm={remove}
	/>
{/if}
