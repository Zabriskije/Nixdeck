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
		label,
		stats,
		times
	}: {
		/** Names the card for screen readers. */
		label: string;
		stats: Stat[];
		/** When each chart value was read, oldest first. */
		times: number[];
	} = $props();

	// The moment hovered, shared by every chart in the card.
	let hover = $state<number | null>(null);

	// As many stats a row as fit at their narrowest, in rows as even as they can be, the shorter
	// ones first: five go 5, then 2 + 3, then 1 + 2 + 2, then one a row.
	const narrowest = 12; // rem
	const gap = 1.25; // rem, between the stats in a row
	const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
	let width = $state(0);
	const layout = $derived.by(() => {
		const n = stats.length;
		const fit = Math.max(1, Math.floor((width / rem + gap) / (narrowest + gap)));
		const rows = Math.ceil(n / fit);
		const short = Math.floor(n / rows);
		const long = n % rows; // rows holding one more, placed last
		const sizes = Array.from({ length: rows }, (_, r) => (r < rows - long ? short : short + 1));
		// A grid both row sizes divide, so each stat spans its share of the row.
		const columns = long ? short * (short + 1) : short;
		const cells: { span: number; start: boolean }[] = [];
		for (const size of sizes)
			for (let i = 0; i < size; i++) cells.push({ span: columns / size, start: i === 0 });
		return { columns, cells };
	});
</script>

<Card class="usage-card" aria-label={label}>
	<div
		class="stats"
		bind:clientWidth={width}
		style:--columns={layout.columns}
		style:--gap="{gap}rem"
	>
		{#each stats as stat, i (stat.label)}
			<div
				class="stat"
				class:row-start={layout.cells[i]?.start}
				style:grid-column="span {layout.cells[i]?.span ?? 1}"
			>
				<span class="label"><stat.icon /><span class="trim-text">{stat.label}</span></span>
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
		padding: var(--card-padding);
	}

	/* Each stat spans four rows of the same grid, so the charts line up even where a detail is
	   missing. */
	.stats {
		display: grid;
		grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
		gap: 1.5rem var(--gap);
	}

	.stat {
		display: grid;
		grid-row: span 4;
		grid-template-rows: subgrid;
		row-gap: 0.375rem;
		padding-inline-start: var(--gap);
		border-inline-start: 1px solid var(--color-divider);

		&.row-start {
			padding-inline-start: 0;
			border: 0;
		}
	}

	.label {
		display: flex;
		margin-bottom: 0.1875rem;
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
