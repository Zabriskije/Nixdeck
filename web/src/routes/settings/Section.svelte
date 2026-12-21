<!-- A part of a settings page: its title, with what goes beside it, what it is about, and what it
     holds, each kept apart by the section alone. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import CardHead from '#lib/components/CardHead.svelte';

	let {
		title,
		actions,
		description,
		children
	}: {
		title: string;
		/** Beside the title, at the end: a button. */
		actions?: Snippet;
		/** Under the title: a paragraph or a few. */
		description?: Snippet;
		children?: Snippet;
	} = $props();
</script>

<section class="section">
	<div class="head">
		<CardHead {title} level={4} flush>{@render actions?.()}</CardHead>
		{#if description}<div class="description">{@render description()}</div>{/if}
	</div>
	{@render children?.()}
</section>

<style>
	.section {
		display: flex;
		flex-direction: column;
		gap: var(--space-6);
	}

	.head,
	.description {
		display: grid;
		gap: var(--space-1-5);
	}
</style>
