<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from './Button.svelte';
	import Tooltip from './Tooltip.svelte';

	/** A button that opens a list of actions below it (MenuItem). label names it to a screen
	 *  reader, with what it is for ("Open menu for …"). */
	let { label, trigger, children }: { label: string; trigger: Snippet; children: Snippet } =
		$props();

	const id = $props.id();
</script>

<Tooltip text="Open menu">
	<Button
		variant="ghost"
		size="small-square"
		aria-label={label}
		popovertarget="menu-{id}"
		style="anchor-name: --menu-{id}"
	>
		{@render trigger()}
	</Button>
</Tooltip>
<div
	class="menu popover dropdown"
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
	}
</style>
