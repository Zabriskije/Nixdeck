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

<div class={['meter', { idle }]}>
	<span class="label">
		<span>{label ?? percent(value)}</span>
		{#if widest}<span class="sizer" aria-hidden="true">{widest}</span>{/if}
	</span>
	<span class="bar"><Bar {value} {idle} /></span>
</div>

<style>
	/* Too narrow for the bar beside its number, a meter shows the number alone. */
	.meter {
		container-type: inline-size;
		display: flex;
		align-items: center;
		gap: var(--space-4);
		width: 100%;
		min-width: 0;
		letter-spacing: var(--tracking-tight);
	}

	.label {
		flex-shrink: 0;
		display: grid;
		min-width: var(--space-8);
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

	.bar {
		display: contents;
	}

	@container (width < 8.5rem) {
		.bar {
			display: none;
		}
	}
</style>
