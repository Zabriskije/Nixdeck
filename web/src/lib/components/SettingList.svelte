<!-- Settings one under another, each row as tall as a field, so every switch is as far from the
     next, with fields beside it or alone. A row with no field (a switch alone) takes the room up to
     a field's height around its switch, but not past the list's first or last edge: what holds the
     list keeps its own room to what shows.
     With columns, each row is a SettingRow: its fields go in columns, under one another, or under
     their switch in a narrow list. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		columns = 1,
		children
	}: {
		/** The most settings on a row. */
		columns?: number;
		children: Snippet;
	} = $props();
</script>

<div class="box">
	<div class={['setting-list', { columns: columns > 1 }]} style:--setting-columns={columns}>
		{@render children()}
	</div>
</div>

<style>
	.box {
		container-type: inline-size;
	}

	.setting-list {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: center;
		gap: var(--space-2) var(--space-6);

		& > :global(:where(:not(:has(input:not([type='checkbox']), button, textarea)))) {
			padding-block: calc((var(--control-height) - var(--switch-height)) / 2);
		}
		& > :global(:first-child) {
			padding-top: 0;
		}
		& > :global(:last-child) {
			padding-bottom: 0;
		}
	}

	/* As SettingRow's: from the width of the grid with its longest name. */
	@container (width >= 32rem) {
		.columns {
			grid-template-columns: repeat(var(--setting-columns), max-content);
		}
	}
</style>
