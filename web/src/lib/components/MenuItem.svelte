<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import type { Snippet } from 'svelte';
	import Spinner from './Spinner.svelte';

	let {
		icon: Icon,
		children,
		onclick,
		href,
		disabled = false,
		busy = false,
		failed = false
	}: {
		icon: IconComponent;
		children: Snippet;
		onclick?: () => void;
		/** A page to open instead of something to do. */
		href?: string;
		disabled?: boolean;
		/** Doing it: a spinner takes the icon's place. */
		busy?: boolean;
		/** It was just refused. */
		failed?: boolean;
	} = $props();
</script>

{#if href && !disabled}
	<a class="item popover-item" {href} {onclick}>
		<Icon />
		{@render children()}
	</a>
{:else}
	<button type="button" class="item popover-item" class:failed {disabled} {onclick}>
		{#if busy}<Spinner />{:else}<Icon />{/if}
		{@render children()}
	</button>
{/if}

<style>
	.item {
		gap: 0.625rem;
		padding: 0.375rem var(--item-inset);
		font-size: 0.95em;

		:global(.icon) {
			font-size: 1rem;
		}
	}

	.failed {
		color: var(--color-crit);
	}
</style>
