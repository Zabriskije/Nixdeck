<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import type { Snippet } from 'svelte';
	import Spinner from './Spinner.svelte';

	let {
		icon: Icon,
		children,
		onclick,
		href,
		external = false,
		disabled = false,
		busy = false
	}: {
		icon: IconComponent;
		children: Snippet;
		onclick?: () => void;
		/** A page to open instead of something to do. */
		href?: string;
		/** The page opens in a new tab. */
		external?: boolean;
		disabled?: boolean;
		/** Doing it: a spinner takes the icon's place. */
		busy?: boolean;
	} = $props();
</script>

{#if href && !disabled}
	<a
		class="popover-item"
		{href}
		{onclick}
		target={external ? '_blank' : undefined}
		rel={external ? 'noopener noreferrer' : undefined}
	>
		<Icon />
		{@render children()}
	</a>
{:else}
	<button type="button" class="popover-item" {disabled} {onclick}>
		{#if busy}<Spinner />{:else}<Icon />{/if}
		{@render children()}
	</button>
{/if}
