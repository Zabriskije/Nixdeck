<script lang="ts">
	import type { Snippet } from 'svelte';

	/** A button that opens a list of actions below it (MenuItem). */
	let { label, trigger, children }: { label: string; trigger: Snippet; children: Snippet } =
		$props();

	const id = $props.id();
</script>

<button
	type="button"
	class="trigger"
	aria-label={label}
	popovertarget="menu-{id}"
	style:anchor-name="--menu-{id}"
>
	{@render trigger()}
</button>
<div class="menu popover" id="menu-{id}" popover="auto" style:position-anchor="--menu-{id}">
	{@render children()}
</div>

<style>
	.trigger {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.25rem;
		height: var(--space-9);
		padding: 0;
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: transparent;
		transition: background-color var(--duration-default);

		/* As a button's. */
		& > :global(.icon) {
			font-size: var(--icon-size);
		}

		&:active,
		&:has(+ :popover-open) {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-accent) 70%, transparent);
			}
		}
		&:focus-visible {
			outline: 2px solid var(--color-ring);
			outline-offset: 2px;
		}
	}

	.menu {
		inset: auto;
		top: anchor(bottom);
		right: anchor(right);
		margin-top: var(--space-1);
		min-width: 9.5rem;
		position-try-fallbacks: flip-block;
	}
</style>
