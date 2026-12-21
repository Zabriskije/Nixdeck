<!-- Settings one under another, each row as tall as a field, so every switch is as far from the
     next, with fields beside it or alone. A row with no field (a switch alone) takes the room up to
     a field's height around its switch, but not past the list's first or last edge: what holds the
     list keeps its own room to what shows.
     --setting-columns lays out a row's settings in columns, the same for every row. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="setting-list">{@render children()}</div>

<style>
	.setting-list {
		display: grid;
		grid-template-columns: var(--setting-columns, minmax(0, 1fr));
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
</style>
