<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		children,
		class: className = '',
		padding = 'normal',
		...rest
	}: HTMLAttributes<HTMLElement> & {
		children: Snippet;
		/** The room between its edge and what it holds: the card's, a list's (items with their own
		 * room), or none, for what reaches its edges and spaces itself (logs, an editor). */
		padding?: 'normal' | 'compact' | 'none';
	} = $props();
</script>

<section class="card {padding} {className}" {...rest}>
	{@render children()}
</section>

<style>
	.card {
		border: 1px solid var(--color-divider);
		border-radius: var(--radius);
		background: var(--color-card);
		box-shadow: var(--shadow-xs);
	}

	.normal {
		padding: var(--card-padding);
	}

	.compact {
		padding: var(--space-2);
	}
</style>
