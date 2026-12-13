<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import type { Snippet } from 'svelte';

	let {
		icon: Icon,
		children,
		onclick,
		disabled = false
	}: {
		icon: IconComponent;
		children: Snippet;
		onclick?: () => void;
		disabled?: boolean;
	} = $props();
</script>

<button type="button" class="item popover-item" {disabled} {onclick}>
	<Icon />
	{@render children()}
</button>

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
