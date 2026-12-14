<!-- A card's title, with its controls (a filter, a select) pushed to the end. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		title,
		children,
		class: className = ''
	}: { title: string; children?: Snippet; class?: string } = $props();
</script>

<div class="card-head {className}" class:controls={children}>
	<h2><span class="trim-text">{title}</span></h2>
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
		display: flex;
		align-items: center;
		margin-inline-end: auto;
		font-size: 1.5rem;
		font-weight: 600;
		line-height: 1;
		letter-spacing: -0.025em;
	}

	/* As tall as its controls, so they sit as far below it when they wrap. */
	.controls h2 {
		min-height: var(--control-height);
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
