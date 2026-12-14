<!-- A page's title card: the name, with what goes before and after it, and a row of facts. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { IconComponent } from '#lib/icons.ts';
	import Card from './Card.svelte';
	import Tooltip from './Tooltip.svelte';

	export type Fact = { icon: IconComponent; value: string; label?: string };

	let {
		title,
		facts,
		href,
		lead,
		after,
		end
	}: {
		title: string;
		/** Where the title leads, if anywhere. */
		href?: string;
		facts: Fact[];
		/** Before the title, on its line. */
		lead?: Snippet;
		/** After the title, on its line. */
		after?: Snippet;
		/** At the end of the card, beside the title and the facts. */
		end?: Snippet;
	} = $props();
</script>

<Card class="info-card">
	<div class="main">
		<h1>
			{#if lead}{@render lead()}{/if}<span class="title"
				><Tooltip text={title} clipped
					><span class="trim-text ellipsis"
						>{#if href}<a {href}>{title}</a>{:else}{title}{/if}</span
					></Tooltip
				></span
			>{#if after}{@render after()}{/if}
		</h1>
		<div class="row">
			{#each facts as fact (fact.icon)}
				<Tooltip text={fact.label}>
					<span class="fact"
						><span class="separator"></span><fact.icon /><span class="trim-text">{fact.value}</span
						></span
					>
				</Tooltip>
			{/each}
		</div>
	</div>
	{#if end}{@render end()}{/if}
</Card>

<style>
	:global(.info-card) {
		display: flex;
		align-items: center;
		gap: 1rem;
		padding: var(--card-padding);
	}

	.main {
		/* Room the name keeps before the end gives way, short of a menu's button beside it. */
		flex: 1 1 0;
		min-width: min(14rem, 100% - 3.25rem);
		margin-inline-end: auto;
		/* Hides the separator of each line's first fact, which the row pulls past this edge. */
		overflow-x: clip;
	}

	h1 {
		display: flex;
		align-items: center;
		gap: 0.625rem;
		margin-bottom: 1.125rem;
		font-size: 1.6rem;
		font-weight: 600;
		line-height: 2rem;

		/* Only the name gives way. */
		& > :global(:not(.title)) {
			flex-shrink: 0;
		}

		.title {
			display: flex;
			min-width: 0;
		}

		a {
			color: inherit;
			text-decoration: none;
		}
	}

	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		margin-inline-start: calc(-0.75rem - 1px);
		font-size: 0.875rem;
		line-height: 1.25rem;
		color: var(--color-muted);
		white-space: nowrap;
	}

	.fact {
		display: flex;
		align-items: center;
		gap: 0.375rem;

		/* With the fact's own gap after it, as wide as the row's. */
		.separator {
			margin-inline-end: 0.375rem;
		}

		:global(.icon) {
			font-size: 1rem;
		}
	}
</style>
