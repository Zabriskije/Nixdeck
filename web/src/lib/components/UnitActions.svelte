<!-- A container's buttons, or a group's: start or stop, restart, alerts (a group's: all its
     containers') on or off and edit. With fold, when
     they do not fit, a menu holds them instead. A button names the other containers of the file it
     reaches too. -->
<script lang="ts">
	import { pending, run } from '#lib/actions.svelte.ts';
	import type { Action, Unit } from '#lib/api.ts';
	import { files, stacksPath } from '#lib/files.svelte.ts';
	import {
		AlertsOffIcon,
		AlertsOnIcon,
		EditIcon,
		MenuIcon,
		RestartIcon,
		StartIcon,
		StopIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import Button from './Button.svelte';
	import Menu from './Menu.svelte';
	import MenuItem from './MenuItem.svelte';
	import Spinner from './Spinner.svelte';
	import Tooltip from './Tooltip.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { muted } from '#lib/muted.svelte.ts';
	import { settings } from '#lib/settings.svelte.ts';
	import { displayName, reached } from '#lib/units.ts';

	let { unit, fold = false }: { unit: Unit; fold?: boolean } = $props();
	files.load();

	const file = $derived(files.fileOf(unit.name));
	const running = $derived(unit.active === 'active' || unit.active === 'activating');
	/** Its containers: a group's, or itself. */
	const containers = $derived(
		unit.name.endsWith('.target') ? (files.fileOf(unit.name)?.units ?? []) : [unit.name]
	);
	const silent = $derived(muted.all(containers));
	const alerts = $derived({
		label: silent ? 'Turn on alerts' : 'Turn off alerts',
		tooltip: settings.managed ? 'Alerts are managed in `services.sysdeck.settings`' : undefined,
		icon: silent ? AlertsOffIcon : AlertsOnIcon,
		disabled: !muted.ready || !containers.length || settings.locked
	});

	const verbs: Record<Action, string> = { start: 'starts', stop: 'stops', restart: 'restarts' };
	/** The action's name, with the other containers it reaches: a group's, from its containers. */
	function named(name: string, what: Action): string {
		const others = reached(containers, what, live.units.values());
		if (!others.length) return name;
		return `${name}: also ${verbs[what]} ${others.map((u) => `\`${displayName({ name: u })}\``).join(', ')}`;
	}
</script>

{#snippet action(name: string, Icon: IconComponent, what: Action)}
	<Tooltip text={named(name, what)}>
		<Button
			variant="ghost"
			size="small-square"
			aria-label={name}
			disabled={pending.has(unit.name)}
			onclick={() => run(unit.name, what)}
		>
			{#if pending.get(unit.name) === what}<Spinner />{:else}<Icon />{/if}
		</Button>
	</Tooltip>
{/snippet}

<!-- The same, as an item of the menu. -->
{#snippet item(name: string, Icon: IconComponent, what: Action)}
	<MenuItem
		icon={Icon}
		disabled={pending.has(unit.name)}
		busy={pending.get(unit.name) === what}
		onclick={() => run(unit.name, what)}
	>
		{name}
	</MenuItem>
{/snippet}

<div class={['actions', { fold }]}>
	<span class="buttons">
		<span class="group">
			{#if running}
				{@render action('Stop', StopIcon, 'stop')}
			{:else}
				{@render action('Start', StartIcon, 'start')}
			{/if}
			{@render action('Restart', RestartIcon, 'restart')}
		</span>
		<span class="separator"></span>
		<span class="group">
			<Tooltip text={alerts.tooltip ?? alerts.label}>
				<Button
					variant="ghost"
					size="small-square"
					aria-label={alerts.label}
					disabled={alerts.disabled}
					onclick={() => muted.toggle(unit.name, containers)}
				>
					<alerts.icon />
				</Button>
			</Tooltip>
			<!-- Without a file, still there, so the rows' buttons stay in line. -->
			<Tooltip text={file ? 'Edit' : 'Not in the stacks folder'}>
				<Button
					variant="ghost"
					size="small-square"
					aria-label="Edit"
					href={file ? stacksPath(file.name) : undefined}
					disabled={!file}
				>
					<EditIcon />
				</Button>
			</Tooltip>
		</span>
	</span>
	{#if fold}
		<span class="menu">
			<Menu label="Open menu">
				{#snippet trigger()}<MenuIcon />{/snippet}
				{#if running}
					{@render item('Stop', StopIcon, 'stop')}
				{:else}
					{@render item('Start', StartIcon, 'start')}
				{/if}
				{@render item('Restart', RestartIcon, 'restart')}
				<hr />
				<MenuItem
					icon={alerts.icon}
					disabled={alerts.disabled}
					onclick={() => muted.toggle(unit.name, containers)}
				>
					{alerts.label}
				</MenuItem>
				{#if file}
					<MenuItem icon={EditIcon} href={stacksPath(file.name)}>Edit</MenuItem>
				{/if}
			</Menu>
		</span>
	{/if}
</div>

<style>
	.actions {
		display: flex;
		justify-content: end;
		align-items: center;
		gap: var(--space-1);
	}

	/* The actions on the service, then on the app's view of it: twice as far apart, a line
	   between. */
	.buttons {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}

	.group {
		display: flex;
		align-items: center;
		gap: var(--space-1);
	}

	.menu {
		display: none;
	}

	/* As wide as its buttons, and narrower when its place is: then they fold. */
	.fold {
		container: actions / inline-size;
		/* A touch over where they fold, so rounding never folds them. */
		--unfolded: 10.75rem;

		width: var(--unfolded);
		/* The menu's button. */
		min-width: var(--control-height-sm);
		max-width: 100%;
		margin-inline-start: auto;
	}

	/* Narrower than its buttons (four, the separator and the gaps): the menu alone, with them in
	   it. */
	@container actions (width < 10.6rem) {
		.buttons {
			display: none;
		}

		.menu {
			display: contents;
		}
	}
</style>
