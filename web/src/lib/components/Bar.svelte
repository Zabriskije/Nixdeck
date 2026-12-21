<script lang="ts">
	import { level } from '#lib/format.ts';

	/** A share in percent as a filled bar, colored by its level; idle draws it greyed out. */
	let {
		value,
		idle = false,
		thickness = '1em',
		round = 'var(--radius-sm)'
	}: { value: number; idle?: boolean; thickness?: string; round?: string } = $props();
</script>

<span class="track" style:height={thickness} style:border-radius={round}>
	<span
		class="fill"
		style:width="{Math.min(100, value)}%"
		style:background="var(--color-{idle ? 'idle' : level(value)})"
	></span>
</span>

<style>
	.track {
		display: grid;
		flex: 1;
		min-width: var(--space-8);
		overflow: hidden;
		background: var(--color-muted-bg);
	}

	.fill {
		height: 100%;
	}
</style>
