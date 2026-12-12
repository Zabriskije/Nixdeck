<script lang="ts">
	import Card from '#lib/components/Card.svelte';
	import Bar from '#lib/components/Bar.svelte';
	import type { IconComponent } from '#lib/icons.ts';

	export type Stat = {
		icon: IconComponent;
		label: string;
		value: string;
		/** A second line in small type: the parts or the total. */
		detail?: string;
		/** The share in percent, drawn as a bar. */
		share?: number;
	};

	let {
		title,
		icon: Icon,
		stats
	}: { title: string; icon: IconComponent; stats: Stat[] } = $props();
</script>

<Card class="usage-card">
	<h2><Icon />{title}</h2>
	<div class="stats">
		{#each stats as stat (stat.label)}
			<div class="stat">
				<span class="label"><stat.icon />{stat.label}</span>
				<span class="value tabular">{stat.value}</span>
				{#if stat.share !== undefined}
					<Bar value={stat.share} thickness="0.375rem" round="999px" />
				{/if}
				{#if stat.detail}<span class="detail tabular">{stat.detail}</span>{/if}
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

	.stats {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
		row-gap: 1rem;
	}

	.stat {
		display: grid;
		align-content: start;
		gap: 0.375rem;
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
		color: var(--color-muted);
		font-size: 0.75rem;
	}
</style>
