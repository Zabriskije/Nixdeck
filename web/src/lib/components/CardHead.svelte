<!-- A card's title, with its controls (a filter, a select) pushed to the end. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		title,
		children,
		class: className = '',
		level = 2
	}: {
		title: string;
		children?: Snippet;
		class?: string;
		/** 4 for a part of a card, under its own title. */
		level?: 2 | 4;
	} = $props();
</script>

<div class="card-head {className}" class:controls={children}>
	<svelte:element this={`h${level}`} class="title" class:part={level === 4}
		><Tooltip whole={title}><span class="trim-text ellipsis">{title}</span></Tooltip
		></svelte:element
	>
	{@render children?.()}
</div>

<style>
	.card-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 2rem;
		margin-bottom: 1rem;
	}

	.title {
		display: flex;
		margin-block: 0;
		align-items: center;
		min-width: 0;
		margin-inline-end: auto;
		font-size: 1.5rem;
		font-weight: 600;
		line-height: 1;
		letter-spacing: -0.025em;
	}

	.part {
		font-size: 1.125rem;
		font-weight: 500;
		letter-spacing: normal;
	}

	/* As tall as its controls, so they sit as far below it when they wrap. */
	.controls .title {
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
