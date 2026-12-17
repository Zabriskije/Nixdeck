<!-- A container's buttons, or a group's: start or stop, restart, alerts, and the menu. With fold,
     buttons that do not fit go into the menu. A button names the other containers of the file it
     reaches too. -->
<script lang="ts">
	import { pending, refused, run } from '#lib/actions.svelte.ts';
	import type { Action, Unit } from '#lib/api.ts';
	import { copy } from '#lib/clipboard.ts';
	import { files, stackPath } from '#lib/files.svelte.ts';
	import {
		NotificationsIcon,
		CopyIcon,
		DeleteIcon,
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

	const running = $derived(unit.active === 'active' || unit.active === 'activating');

	const verbs: Record<Action, string> = { start: 'starts', stop: 'stops', restart: 'restarts' };
	/** The action's name, with the other containers of the file it reaches. */
	function named(name: string, what?: Action): string {
		const file = what && files.fileOf(unit.name);
		if (!file || !what || !file.units.includes(unit.name)) return name;
		const others = reached(file, unit.name, what, (u) => {
			const active = live.units.get(u)?.active;
			return active === 'active' || active === 'activating';
		});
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
	</span>
	<Menu label="Open menu">
		{#snippet trigger()}<MenuIcon />{/snippet}
		{#if fold}
			<span class="folded">
				{#if running}
					{@render item('Stop', StopIcon, 'stop')}
				{:else}
					{@render item('Start', StartIcon, 'start')}
				{/if}
				{@render item('Restart', RestartIcon, 'restart')}
				<hr />
				{@render item('Alerts', NotificationsIcon)}
				<hr />
			</span>
		{/if}
		{#if files.fileOf(unit.name)}
			<MenuItem icon={EditIcon} href={stackPath(files.fileOf(unit.name)?.name)}>Edit</MenuItem>
		{/if}
		<MenuItem icon={CopyIcon} onclick={() => copy(unit.name)}>Copy name</MenuItem>
		{#if files.of(unit.name)}
			<MenuItem icon={DeleteIcon} disabled>Delete</MenuItem>
		{/if}
	</Menu>
</div>

<style>
	.actions {
		display: flex;
		justify-content: end;
		align-items: center;
		gap: 0.25rem;

		:global(.icon) {
			font-size: 1.1em;
		}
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

	.folded {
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

		.folded {
			display: contents;
		}
	}
</style>
