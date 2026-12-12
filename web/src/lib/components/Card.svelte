<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		children,
		class: className = '',
		...rest
	}: HTMLAttributes<HTMLElement> & { children: Snippet } = $props();
</script>

<section class="card {className}" {...rest}>
	{@render children()}
</section>

<style>
	.card {
		border: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent);
		border-radius: var(--radius);
		background: var(--color-card);
		box-shadow: var(--shadow-xs);
	}
</style>
