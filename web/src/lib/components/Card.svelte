<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		children,
		class: className = '',
		padding = 'normal',
		sections = false,
		...rest
	}: HTMLAttributes<HTMLElement> & {
		children: Snippet;
		/** The room between its edge and what it holds: the card's, a list's (items with their own
		 * room), or none, for what reaches its edges and spaces itself (logs, an editor). */
		padding?: 'normal' | 'compact' | 'none';
		/** What it holds are parts apart by a line, with more room on either side. */
		sections?: boolean;
	} = $props();
</script>

<section class={['card', padding, className, { sections }]} {...rest}>
	{@render children()}
</section>

<style>
	/* Positioned, for what sits over a corner (.card-corner). */
	.card {
		position: relative;
		border: 1px solid var(--color-divider);
		border-radius: var(--radius);
		background: var(--color-card);
		box-shadow: var(--shadow-xs);
	}

	/* What it holds, one under the other: a card that lays it out otherwise says so in its class. */
	:where(.card) {
		display: flex;
		flex-direction: column;
		gap: var(--space-4);
	}

	.normal {
		padding: var(--card-padding);
	}

	.compact {
		padding: var(--space-2);
	}

	:where(.compact) {
		gap: var(--space-2);
	}

	:where(.sections) {
		gap: var(--space-8);
	}
</style>
