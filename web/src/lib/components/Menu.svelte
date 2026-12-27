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
		tip = 'Open menu',
		disabled = false
	}: {
		label: string;
		trigger: Snippet;
		children: Snippet;
		/** The button is a pill among others, with the list below its start. */
		pill?: boolean;
		/** The button's tooltip. */
		tip?: string;
		/** None of its actions can be done: it does not open. */
		disabled?: boolean;
	} = $props();

	const id = $props.id();
</script>

<Tooltip text={tip}>
	{#if pill}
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
<div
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

		right: anchor(right);
		min-width: var(--menu-min);

		&.start {
			right: auto;
			left: anchor(left);
		}
	}
</style>
