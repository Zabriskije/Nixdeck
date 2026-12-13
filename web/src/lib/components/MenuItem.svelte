<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import type { Snippet } from 'svelte';

	let {
		icon: Icon,
		children,
		onclick,
		href,
		disabled = false
	}: {
		icon: IconComponent;
		children: Snippet;
		onclick?: () => void;
		/** A page to open instead of something to do. */
		href?: string;
		disabled?: boolean;
	} = $props();
</script>

{#if href && !disabled}
	<a class="item popover-item" {href} {onclick}>
		<Icon />
		{@render children()}
	</a>
{:else}
	<button type="button" class="item popover-item" {disabled} {onclick}>
		<Icon />
		{@render children()}
	</button>
{/if}

<style>
	.item {
		gap: 0.625rem;
		padding: 0.375rem 0.625rem;
		font-size: 0.95em;

		:global(.icon) {
			font-size: 1rem;
		}
	}
</style>
