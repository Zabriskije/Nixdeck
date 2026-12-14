<!-- A card's title, with its controls (a filter, a select) pushed to the end. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		title,
		children,
		class: className = ''
	}: { title: string; children?: Snippet; class?: string } = $props();
</script>

<div class="card-head {className}">
	<h2 class="trim-text">{title}</h2>
	{@render children?.()}
</div>

<style>
	.card-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		margin-bottom: 1rem;
	}

	h2 {
		margin-inline-end: auto;
		font-size: 1.5rem;
		font-weight: 600;
		line-height: 1;
		letter-spacing: -0.025em;
	}

	.card-head :global(.filter) {
		width: 20rem;
	}

	@media (width < 48rem) {
		.card-head :global(.filter) {
			width: 100%;
		}
	}
</style>
