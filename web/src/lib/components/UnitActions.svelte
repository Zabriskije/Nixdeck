<!-- A container's buttons: start or stop, restart, alerts, and the menu. -->
<script lang="ts">
	import { pending, refused, run } from '#lib/actions.svelte.ts';
	import type { Action, Unit } from '#lib/api.ts';
	import { copy } from '#lib/clipboard.ts';
	import {
		AlertsIcon,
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

	let { unit }: { unit: Unit } = $props();
</script>

<!-- Without what, a button still to come. -->
{#snippet action(name: string, Icon: IconComponent, what?: Action)}
	{@const failure = refused.get(unit.name)}
	{@const failed = what && failure?.action === what}
	<Tooltip text={failed ? `${name} failed: ${failure?.error}` : name}>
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

<div class="actions">
	{#if unit.active === 'active' || unit.active === 'activating'}
		{@render action('Stop', StopIcon, 'stop')}
	{:else}
		{@render action('Start', StartIcon, 'start')}
	{/if}
	{@render action('Restart', RestartIcon, 'restart')}
	{@render action('Alerts', AlertsIcon)}
	<Menu label="Open menu">
		{#snippet trigger()}<MenuIcon />{/snippet}
		<MenuItem icon={CopyIcon} onclick={() => copy(unit.name)}>Copy name</MenuItem>
		<MenuItem icon={EditIcon} disabled>Edit</MenuItem>
		<MenuItem icon={DeleteIcon} disabled>Delete</MenuItem>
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
</style>
