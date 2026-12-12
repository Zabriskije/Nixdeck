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
<div class="menu" id="menu-{id}" popover="auto" style:position-anchor="--menu-{id}">
	{@render children()}
</div>

<style>
	.trigger {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: transparent;
		transition: background-color 150ms;

		&:hover,
		&:has(+ :popover-open) {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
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
		margin: 0.25rem 0 0;
		min-width: 9.5rem;
		padding: 0.25rem;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
		background: var(--color-popover);
		color: var(--color-text);
		box-shadow:
			0 4px 6px -1px rgb(0 0 0 / 0.1),
			0 2px 4px -2px rgb(0 0 0 / 0.1);
		position-try-fallbacks: flip-block;
	}
</style>
