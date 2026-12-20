<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import type { IconComponent } from '#lib/icons.ts';

	type Props = HTMLInputAttributes & {
		/** Drawn inside the field, at its start. */
		icon?: IconComponent;
		/** Drawn inside the field, at its end: room for one small button. */
		end?: Snippet;
		/** Marks the field wrong. */
		invalid?: boolean;
		/** The input element itself. */
		ref?: HTMLInputElement;
		/** As wide as what it holds (a time), not as its place. */
		fit?: boolean;
	};
	let {
		value = $bindable(),
		ref = $bindable(),
		icon: Icon,
		end,
		invalid = false,
		fit = false,
		class: className = '',
		...rest
	}: Props = $props();
</script>

<div class="input {className}" class:fit class:with-icon={Icon} class:with-end={end}>
	{#if Icon}<span class="start"><Icon /></span>{/if}
	<input bind:value bind:this={ref} aria-invalid={invalid || undefined} {...rest} />
	{#if end}<span class="end">{@render end()}</span>{/if}
</div>

<style>
	.input {
		position: relative;
		/* Narrower than a field's own width, when its place is. */
		min-width: 0;
	}

	input {
		width: 100%;
		height: var(--control-height);
		padding: 0.5rem 1rem;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
		background: var(--color-bg);
		color: var(--color-text);
		font: inherit;
		font-size: 0.875rem;
		text-overflow: ellipsis;

		&::placeholder {
			color: var(--color-muted);
		}
		&:focus-visible {
			outline: 2px solid var(--color-ring);
			outline-offset: 2px;
		}
		&:disabled {
			opacity: 0.5;
		}
		&[aria-invalid] {
			border-color: var(--color-crit);
		}
	}

	.fit {
		width: max-content;

		input {
			width: auto;
		}
	}

	.with-icon input {
		padding-inline-start: 2.25rem;
	}
	.with-end input {
		padding-inline-end: 2.5rem;
	}

	.start,
	.end {
		position: absolute;
		top: 50%;
		display: inline-flex;
		translate: 0 -50%;
	}
	.start {
		left: 0.75rem;
		color: var(--color-muted);
		font-size: 1rem;
		pointer-events: none;
	}
	.end {
		right: 0.25rem;
	}
</style>
