<!-- A row of a SettingList with columns: a switch, then its fields, or a switch alone across them. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="setting-row">{@render children()}</div>

<style>
	.setting-row {
		grid-column: 1 / -1;

		&:has(> :global(:nth-child(2))) {
			display: contents;
		}

		/* Its own row, also after one with fewer fields. */
		& > :global(:first-child) {
			grid-column-start: 1;
		}
	}

	/* Narrower than the grid with its longest name: the switch alone, its fields under it, and each
	   on its own line when they do not fit on one; every line as tall as a field, apart as the
	   list's rows, so the switches stay where they were. */
	@container (width < 32rem) {
		.setting-row:has(> :global(:nth-child(2))) {
			display: flex;
			flex-wrap: wrap;
			gap: var(--space-2) var(--space-6);

			/* Alone on its line (a setting's widest is less), centered in a field's height. */
			& > :global(:first-child) {
				flex-basis: 100%;
				justify-content: center;
				max-width: none;
				min-height: var(--control-height);
			}
		}
	}
</style>
