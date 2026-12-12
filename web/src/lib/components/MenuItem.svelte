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

<button type="button" class="item" {disabled} {onclick}>
	<Icon />
	{@render children()}
</button>

<style>
	.item {
		display: flex;
		align-items: center;
		gap: 0.625rem;
		width: 100%;
		padding: 0.375rem 0.625rem;
		border: 0;
		border-radius: var(--radius-sm);
		background: transparent;
		font-size: 0.95em;
		text-align: start;

		&:hover,
		&:focus-visible {
			outline: none;
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
		&:disabled {
			opacity: 0.5;
			pointer-events: none;
		}
		:global(.icon) {
			font-size: 1rem;
		}
	}
</style>
