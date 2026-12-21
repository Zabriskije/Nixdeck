<script lang="ts">
	import { level } from '#lib/format.ts';

	/** A share in percent as a filled bar, colored by its level; idle draws it greyed out. */
	let { value, idle = false }: { value: number; idle?: boolean } = $props();
</script>

<span class="track">
	<span
		class="fill"
		style:width="{Math.min(100, value)}%"
		style:background="var(--color-{idle ? 'idle' : level(value)})"
	></span>
</span>

<style>
	/* As tall as its line's letters. */
	.track {
		display: grid;
		flex: 1;
		min-width: var(--space-8);
		height: 1em;
		border-radius: var(--radius-sm);
		overflow: hidden;
		background: var(--color-muted-bg);
	}

	.fill {
		height: 100%;
	}
</style>
