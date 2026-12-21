<!-- A card's title, with what goes beside it pushed to the end: its tools (a filter, a select,
     their buttons) together, as close as a field's buttons. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import Tools from './Tools.svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		title,
		children,
		tools,
		class: className = '',
		level = 2,
		flush = false
	}: {
		title: string;
		/** What sits apart from the tools, before them: a count, a lone button. */
		children?: Snippet;
		/** The controls, kept together. */
		tools?: Snippet;
		class?: string;
		/** 4 for a part of a card, under its own title. */
		level?: 2 | 4;
		/** No space below: what holds it spaces it. */
		flush?: boolean;
	} = $props();
</script>

<div class="card-head {className}" class:controls={children || tools} class:flush>
	<svelte:element this={`h${level}`} class="title" class:part={level === 4}
		><Tooltip whole={title}><span class="trim-text ellipsis">{title}</span></Tooltip
		></svelte:element
	>
	{@render children?.()}
	{#if tools}<Tools class="card-tools">{@render tools()}</Tools>{/if}
</div>

<style>
	.card-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3) var(--space-8);
		margin-bottom: var(--space-4);
	}

	.flush {
		margin-bottom: 0;
	}

	.title {
		display: flex;
		margin-block: 0;
		align-items: center;
		min-width: 0;
		margin-inline-end: auto;
		font-size: var(--text-2xl);
		font-weight: 600;
		line-height: 1;
		letter-spacing: -0.025em;
	}

	.part {
		font-size: var(--text-lg);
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

	/* Narrow, the tools take a line of their own: the filter first, taking the room the
	   buttons leave. */
	@media (width < 48rem) {
		.card-head :global(.card-tools) {
			width: 100%;
		}

		.card-head :global(.filter) {
			flex: 1;
			order: -1;
			width: auto;
			min-width: 0;
		}
	}
</style>
