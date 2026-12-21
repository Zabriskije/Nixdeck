<script lang="ts">
	import Card from '#lib/components/Card.svelte';
	import Chart, { type Series } from '#lib/components/Chart.svelte';
	import type { IconComponent } from '#lib/icons.ts';
	import { historySpan } from '#lib/history.ts';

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
	const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
	let width = $state(0);
	let grid = $state<HTMLElement>();
	// Between the stats in a row, as the style says.
	const gap = $derived(grid ? parseFloat(getComputedStyle(grid).columnGap) : 0);
	const layout = $derived.by(() => {
		const n = stats.length;
		const fit = Math.max(1, Math.floor((width + gap) / (narrowest * rem + gap)));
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

<Card aria-label={label}>
	<div class="stats" bind:this={grid} bind:clientWidth={width} style:--columns={layout.columns}>
		{#each stats as stat, i (stat.label)}
			<div
				class="stat"
				class:row-start={layout.cells[i]?.start}
				style:grid-column="span {layout.cells[i]?.span ?? 1}"
			>
				<span class="head">
					<span class="label"><stat.icon /><span class="trim-text">{stat.label}</span></span>
					<span class="value">{stat.value}</span>
				</span>
				<span class="detail">{stat.detail ?? ''}</span>
				{#if stat.chart}
					<Chart {times} span={historySpan} {...stat.chart} bind:hover />
				{/if}
			</div>
		{/each}
	</div>
</Card>

<style>
	/* Each stat spans three rows of the same grid, so the charts line up even where a detail is
	   missing. */
	.stats {
		display: grid;
		grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
		--gap: var(--space-5);

		gap: var(--space-6) var(--gap);
	}

	.stat {
		display: grid;
		grid-row: span 3;
		grid-template-rows: subgrid;
		row-gap: var(--space-1-5);
		padding-inline-start: var(--gap);
		border-inline-start: 1px solid var(--color-divider);

		&.row-start {
			padding-inline-start: 0;
			border: 0;
		}
	}

	.head {
		display: grid;
		gap: var(--space-2-5);
	}

	.label {
		display: flex;
		align-items: center;
		gap: var(--space-1-5);
		color: var(--color-muted);
		font-size: var(--text-sm);
		line-height: var(--leading-sm);

		:global(.icon) {
			font-size: var(--icon-size-sm);
		}
	}

	.value {
		font-size: var(--text-xl);
		font-weight: 600;
		line-height: var(--leading-xl);
		letter-spacing: var(--tracking-tight);
	}

	.detail {
		min-height: var(--space-4);
		color: var(--color-muted);
		font-size: var(--text-xs);
		line-height: var(--leading-xs);
	}
</style>
