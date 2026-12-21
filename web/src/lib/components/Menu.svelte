<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from './Button.svelte';

	/** A button that opens a list of actions below it (MenuItem). */
	let { label, trigger, children }: { label: string; trigger: Snippet; children: Snippet } =
		$props();

	const id = $props.id();
</script>

<Button
	variant="ghost"
	size="small-square"
	aria-label={label}
	popovertarget="menu-{id}"
	style="anchor-name: --menu-{id}"
>
	{@render trigger()}
</Button>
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
