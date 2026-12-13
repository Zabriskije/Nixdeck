<script lang="ts">
	import { percent } from '#lib/format.ts';
	import Bar from './Bar.svelte';

	/**
	 * value is the share in percent; label replaces the printed percent (a size, say). widest is the
	 * longest label in the column: every meter takes its width, so the bars start together.
	 */
	let {
		value,
		label,
		widest,
		idle = false
	}: { value: number; label?: string; widest?: string; idle?: boolean } = $props();
</script>

<div class="meter tabular" class:idle>
	<span class="label">
		<span>{label ?? percent(value)}</span>
		{#if widest}<span class="sizer" aria-hidden="true">{widest}</span>{/if}
	</span>
	<Bar {value} {idle} />
</div>

<style>
	.meter {
		display: flex;
		align-items: center;
		gap: 1rem;
		width: 100%;
		min-width: 0;
		letter-spacing: -0.025em;
	}

	.label {
		flex-shrink: 0;
		display: grid;
		min-width: 2rem;
		white-space: nowrap;

		> * {
			grid-area: 1 / 1;
		}
	}

	.idle .label {
		color: var(--color-muted);
	}

	.sizer {
		visibility: hidden;
	}
</style>
