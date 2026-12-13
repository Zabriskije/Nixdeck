<script lang="ts">
	import Card from '#lib/components/Card.svelte';
	import Chart, { type Series } from '#lib/components/Chart.svelte';
	import type { IconComponent } from '#lib/icons.ts';
	import { historySpan } from '#lib/live.svelte.ts';

	export type Stat = {
		icon: IconComponent;
		label: string;
		value: string;
		/** A second line in small type: the parts or the total. */
		detail?: string;
		/** Drawn over the last hour, under the value. */
		chart?: { series: Series[]; format: (value: number) => string; min?: number; floor?: number };
	};

	let {
		title,
		icon: Icon,
		stats,
		times
	}: {
		title: string;
		icon: IconComponent;
		stats: Stat[];
		/** When each chart value was read, oldest first. */
		times: number[];
	} = $props();

	// The moment hovered, shared by every chart in the card.
	let hover = $state<number | null>(null);
</script>

<Card class="usage-card">
	<h2><Icon />{title}</h2>
	<div class="stats">
		{#each stats as stat (stat.label)}
			<div class="stat">
				<span class="label"><stat.icon />{stat.label}</span>
				<span class="value tabular">{stat.value}</span>
				<span class="detail tabular">{stat.detail ?? ''}</span>
				{#if stat.chart}
					<Chart {times} span={historySpan} {...stat.chart} bind:hover />
				{/if}
			</div>
		{/each}
	</div>
</Card>

<style>
	:global(.usage-card) {
		padding: 1rem 1.5rem 1.25rem;
	}

	h2 {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 1rem;
		color: var(--color-muted);
		font-size: 0.875rem;
		font-weight: 500;

		:global(.icon) {
			font-size: 1rem;
		}
	}

	/* Each stat spans four rows of the same grid, so the charts line up even where a detail is
	   missing. */
	.stats {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
		row-gap: 1rem;
	}

	.stat {
		display: grid;
		grid-row: span 4;
		grid-template-rows: subgrid;
		row-gap: 0.375rem;
		padding: 0 1.25rem;
		border-inline-start: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent);

		&:first-child {
			padding-inline-start: 0;
			border: 0;
		}
	}

	.label {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		color: var(--color-muted);
		font-size: 0.8125rem;

		:global(.icon) {
			font-size: 0.875rem;
		}
	}

	.value {
		font-size: 1.375rem;
		font-weight: 600;
		line-height: 1.75rem;
		letter-spacing: -0.02em;
	}

	.detail {
		min-height: 1rem;
		color: var(--color-muted);
		font-size: 0.75rem;
	}
</style>
