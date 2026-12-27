<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from './Button.svelte';
	import Tooltip from './Tooltip.svelte';

	/** A button that opens a list of actions below it (MenuItem). label names it to a screen
	 *  reader, with what it is for ("Open menu for …"). */
	let {
		label,
		trigger,
		children,
		pill = false,
		framed = false,
		tip = 'Open menu',
		disabled = false
	}: {
		label: string;
		trigger: Snippet;
		children: Snippet;
		/** The button is a pill among others, with the list below its start. */
		pill?: boolean;
		/** The button is framed and shows its label, after the trigger's icon; a choice closes the list. */
		framed?: boolean;
		/** The button's tooltip. */
		tip?: string;
		/** None of its actions can be done: it does not open. */
		disabled?: boolean;
	} = $props();

	const id = $props.id();
	let list = $state<HTMLElement>();
</script>

<Tooltip text={framed ? undefined : tip}>
	{#if framed}
		<Button {label} {disabled} popovertarget="menu-{id}" style="anchor-name: --menu-{id}">
			{@render trigger()}
		</Button>
	{:else if pill}
		<button
			type="button"
			class="pill pill-text pill-action"
			aria-label={label}
			{disabled}
			popovertarget="menu-{id}"
			style="anchor-name: --menu-{id}"
		>
			{@render trigger()}
		</button>
	{:else}
		<Button
			variant="ghost"
			size="small-square"
			aria-label={label}
			{disabled}
			popovertarget="menu-{id}"
			style="anchor-name: --menu-{id}"
		>
			{@render trigger()}
		</Button>
	{/if}
</Tooltip>
<!-- The items are buttons, which the keyboard clicks too. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
	bind:this={list}
	onclick={() => framed && list?.hidePopover()}
	class={['menu popover dropdown', { start: pill }]}
	id="menu-{id}"
	popover="auto"
	style:position-anchor="--menu-{id}"
>
	{@render children()}
</div>

<style>
	.menu {
		--menu-min: 9.5rem;

		/* Whole on the other side of its button when it would come too close to the window's edge. */
		right: anchor(right);
		left: var(--space-2);
		justify-self: end;
		width: max-content;
		min-width: var(--menu-min);
		max-width: calc(100vw - 2 * var(--space-2));

		&.start {
			right: var(--space-2);
			left: anchor(left);
			justify-self: start;
		}
	}
</style>
