<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Props = HTMLButtonAttributes & {
		children: Snippet;
		/** ghost: no frame until hovered; outline: a framed button on the page's background. */
		variant?: 'ghost' | 'outline';
		/** square: room for one icon; small-square: a smaller one, for table rows. */
		size?: 'default' | 'square' | 'small-square';
	};
	let {
		children,
		variant = 'outline',
		size = 'default',
		type = 'button',
		class: className = '',
		...rest
	}: Props = $props();
</script>

<button {type} class="button {variant} {size} {className}" {...rest}>
	{@render children()}
</button>

<style>
	.button {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 0.25rem;
		height: 2.5rem;
		padding: 0.5rem 1rem;
		border: 1px solid transparent;
		border-radius: var(--radius-md);
		background: transparent;
		font-size: 0.875rem;
		font-weight: 500;
		line-height: 1.25rem;
		white-space: nowrap;
		transition: background-color 150ms;

		&:hover {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
		&:focus-visible {
			outline: 2px solid var(--color-ring);
			outline-offset: 2px;
		}
		&:disabled {
			opacity: 0.5;
			pointer-events: none;
		}
	}

	.outline {
		border-color: var(--color-border);
		background: var(--color-bg);

		&:hover {
			background: color-mix(in srgb, var(--color-accent) 50%, var(--color-bg));
		}
	}

	.square {
		width: 2.5rem;
		padding: 0;
	}

	.small-square {
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
	}
</style>
