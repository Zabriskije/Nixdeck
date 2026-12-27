<!-- A card's title, and its description under it, with what goes beside them pushed to the end:
     its tools (a filter, a select, their buttons) together, as close as a field's buttons. What
     does not fit beside them goes below, and they stay where they were. -->
<script lang="ts">
	import type { ComponentProps, Snippet } from 'svelte';
	import Locked from './Locked.svelte';
	import Tools from './Tools.svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		title,
		locked,
		children,
		description,
		tools,
		class: className = '',
		level = 2
	}: {
		title: string;
		/** Beside the title: what sets all the card holds, elsewhere. Lower than the title, so it moves
		 *  neither it nor what is below. */
		locked?: Pick<ComponentProps<typeof Locked>, 'text' | 'more'>;
		/** What sits apart from the tools, before them: a count, a lone button. */
		children?: Snippet;
		/** Under the title: a paragraph or a few. */
		description?: Snippet;
		/** The controls, kept together. */
		tools?: Snippet;
		class?: string;
		/** 4 for a part of a card, under its own title. */
		level?: 2 | 4;
	} = $props();
</script>

<div class={['card-head', className, { described: description }]}>
	<div class="heading">
		<svelte:element this={`h${level}`} class={['title card-title', { part: level === 4 }]}>
			<Tooltip whole={title}><span class="trim-text ellipsis">{title}</span></Tooltip>
		</svelte:element>
		{#if description}<div class="description">{@render description()}</div>{/if}
	</div>
	{#if locked}<Locked {...locked} trimmed />{/if}
	{@render children?.()}
	{#if tools}<Tools class="card-tools">{@render tools()}</Tools>{/if}
</div>

<style>
	.card-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3) var(--space-8);
	}

	/* With a description, what is beside them lines up with the title's top: centered on both,
	   it would set them lower than once it has gone below. */
	.described {
		align-items: start;
	}

	.heading {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-1-5);
		min-width: 0;
		margin-inline-end: auto;
	}

	.title {
		display: flex;
		margin-block: 0;
		align-items: center;
		min-width: 0;
	}

	/* Its paragraphs apart by their leading alone: the title above is trimmed to its letters, they
	   are not, so a gap would set them further apart than from the title. */
	.description {
		display: grid;
	}

	.part {
		font-size: var(--text-lg);
		line-height: 1;
		font-weight: 500;
		letter-spacing: normal;
	}

	.card-head :global(.filter) {
		width: var(--width-xs);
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
