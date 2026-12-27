<!-- The containers' links, a LinkRow each: their containers, names and addresses in columns, or one
     under the other in a narrow list. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="box"><div class="link-list">{@render children()}</div></div>

<style>
	.box {
		container: links / inline-size;
	}

	.link-list {
		--name-most: 12rem;
		--text-width: 10rem;

		display: grid;
		grid-template-columns: fit-content(var(--name-most)) var(--text-width) minmax(0, 1fr) auto;
		gap: var(--space-2) var(--space-3);
	}

	/* The name with its button, then each field on its own line; the rows further apart than their
	   lines. */
	@container links (width < 36rem) {
		.link-list {
			grid-template-columns: minmax(0, 1fr) auto;
			row-gap: var(--space-6);
		}
	}
</style>
