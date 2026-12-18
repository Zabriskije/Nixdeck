<!-- A container's buttons, or a group's: start or stop, restart, alerts and edit. With fold, when
     they do not fit, a menu holds them instead. A button names the other containers of the file it
     reaches too. -->
<script lang="ts">
	import { pending, refused, run } from '#lib/actions.svelte.ts';
	import type { Action, Unit } from '#lib/api.ts';
	import { files, stackPath } from '#lib/files.svelte.ts';
	import {
		NotificationsIcon,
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
	import { displayName, reached } from '#lib/units.ts';

	let { unit, fold = false }: { unit: Unit; fold?: boolean } = $props();
	files.load();

	const file = $derived(files.fileOf(unit.name));
	const running = $derived(unit.active === 'active' || unit.active === 'activating');

	const verbs: Record<Action, string> = { start: 'starts', stop: 'stops', restart: 'restarts' };
	/** The action's name, with the other containers it reaches: a group's, from its containers. */
	function named(name: string, what?: Action): string {
		if (!what) return name;
		const from = unit.name.endsWith('.target')
			? (files.fileOf(unit.name)?.units ?? [])
			: [unit.name];
		const others = reached(from, what, live.units.values());
		if (!others.length) return name;
		return `${name}: also ${verbs[what]} ${others.map((u) => `\`${displayName({ name: u })}\``).join(', ')}`;
	}
</script>

<!-- Without what, a button still to come. -->
{#snippet action(name: string, Icon: IconComponent, what?: Action)}
	{@const failure = refused.get(unit.name)}
	{@const failed = what && failure?.action === what}
	<Tooltip text={failed ? `${name} failed: ${failure?.error}` : named(name, what)}>
		<Button
			variant="ghost"
			size="small-square"
			aria-label={name}
			class={failed ? 'failed' : ''}
			disabled={!what || pending.has(unit.name)}
			onclick={() => what && run(unit.name, what)}
		>
			{#if what && pending.get(unit.name) === what}<Spinner />{:else}<Icon />{/if}
		</Button>
	</Tooltip>
{/snippet}

<!-- The same, as an item of the menu. -->
{#snippet item(name: string, Icon: IconComponent, what?: Action)}
	<MenuItem
		icon={Icon}
		disabled={!what || pending.has(unit.name)}
		busy={what && pending.get(unit.name) === what}
		failed={what && refused.get(unit.name)?.action === what}
		onclick={() => what && run(unit.name, what)}>{name}</MenuItem
	>
{/snippet}

<div class="actions" class:fold>
	<span class="buttons">
		{#if running}
			{@render action('Stop', StopIcon, 'stop')}
		{:else}
			{@render action('Start', StartIcon, 'start')}
		{/if}
		{@render action('Restart', RestartIcon, 'restart')}
		<span class="separator"></span>
		{@render action('Alerts', NotificationsIcon)}
		<!-- Without a file, still there, so the rows' buttons stay in line. -->
		<Tooltip text={file ? 'Edit' : 'Not in the stack folder'}>
			<Button
				variant="ghost"
				size="small-square"
				aria-label="Edit"
				href={file ? stackPath(file.name) : undefined}
				disabled={!file}><EditIcon /></Button
			>
		</Tooltip>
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
				{@render item('Alerts', NotificationsIcon)}
				{#if file}
					<MenuItem icon={EditIcon} href={stackPath(file.name)}>Edit</MenuItem>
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
		gap: 0.25rem;

		:global(.failed) {
			color: var(--color-crit);
		}
	}

	.buttons {
		display: contents;
	}

	.separator {
		margin-inline: 0.25rem;
	}

	.menu {
		display: none;
	}

	/* As wide as its buttons, and narrower when its place is: then they fold. */
	.fold {
		container: actions / inline-size;
		/* A touch over where they fold, so rounding never folds them. */
		width: 10.75rem;
		/* The menu's button. */
		min-width: 2.25rem;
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
