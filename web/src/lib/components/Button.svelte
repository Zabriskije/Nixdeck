<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Props = HTMLButtonAttributes & {
		/** What goes before the label, such as an icon. */
		children?: Snippet;
		/** Its text, which ends in an ellipsis when the button is narrower than it. */
		label?: string;
		/**
		 * ghost: no frame until hovered; outline: a framed button on the page's background;
		 * primary: filled, for a form's one action.
		 */
		variant?: 'ghost' | 'outline' | 'primary';
		/** small: a label in a dense row (a table's header); square: room for one icon;
		 *  small-square: a smaller one, for table rows. */
		size?: 'default' | 'small' | 'square' | 'small-square';
		/** Makes it a link to there, drawn the same. */
		href?: string;
		/** Raised with a shadow, for a button over what scrolls. */
		floating?: boolean;
		/** Its last action failed: drawn in the color of failure, its tooltip saying why. */
		failed?: boolean;
		/** Something about it wants a look: drawn in the color of warning, its tooltip saying what. */
		warned?: boolean;
	};
	let {
		children,
		label,
		variant = 'outline',
		size = 'default',
		type = 'button',
		class: className = '',
		href,
		floating = false,
		failed = false,
		warned = false,
		...rest
	}: Props = $props();
</script>

{#if href}
	<a
		{href}
		class="button {variant} {size} {className}"
		class:floating
		class:failed
		class:warned
		aria-label={rest['aria-label']}
	>
		{@render content()}
	</a>
{:else}
	<button
		{type}
		class="button {variant} {size} {className}"
		class:floating
		class:failed
		class:warned
		{...rest}
	>
		{@render content()}
	</button>
{/if}

{#snippet content()}
	{@render children?.()}{#if label}<span class="label ellipsis">{label}</span>{/if}
{/snippet}

<style>
	.floating {
		box-shadow: var(--shadow-xs);
	}

	.button {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: var(--space-2);
		height: var(--control-height);
		max-width: 100%;
		padding: var(--space-2) var(--space-4);
		border: 1px solid transparent;
		/* Rounder where the button sits in something round. */
		border-radius: var(--button-radius, var(--radius-md));
		background: transparent;
		font-size: var(--text-sm);
		font-weight: 500;
		line-height: var(--leading-sm);
		white-space: nowrap;
		color: inherit;
		text-decoration: none;
		transition: background-color var(--duration-default);

		/* Held down while pressed, and while what it opens is open. */
		&:active,
		&:global(:has(+ :popover-open)) {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-accent) 70%, transparent);
			}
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

		&:active,
		&:global(:has(+ :popover-open)) {
			background: color-mix(in srgb, var(--color-accent) 50%, var(--color-bg));
		}
		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-accent) 50%, var(--color-bg));
			}
		}
	}

	.primary {
		background: var(--color-primary);
		color: var(--color-bg);

		&:active {
			background: color-mix(in srgb, var(--color-primary) 90%, transparent);
		}
		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-primary) 90%, transparent);
			}
		}
	}

	.small {
		height: var(--control-height-sm);
		padding: var(--space-2) var(--space-3);
	}

	/* An icon alone keeps its square whatever squeezes the row. */
	.square {
		flex-shrink: 0;
		width: var(--control-height);
		padding: 0;
	}

	.small-square {
		flex-shrink: 0;
		width: var(--control-height-sm);
		height: var(--control-height-sm);
		padding: 0;
	}

	/* One size for its icon, alone or beside its label, framed or not. */
	/* After .button, whose color it overrides. */
	.failed {
		color: var(--color-crit);
	}

	.warned {
		color: var(--color-warn);
	}

	.button > :global(.icon) {
		font-size: var(--icon-size);
	}
</style>
