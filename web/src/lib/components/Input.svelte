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
		/** As wide as this many digits, with its padding: a number's field. */
		chars?: number;
	};
	let {
		value = $bindable(),
		ref = $bindable(),
		icon: Icon,
		end,
		invalid = false,
		fit = false,
		chars,
		class: className = '',
		...rest
	}: Props = $props();
</script>

<div
	class="input {className}"
	class:fit={fit || chars}
	class:chars
	class:with-icon={Icon}
	class:with-end={end}
>
	<!-- As wide as that many digits in the field's own font, its padding and borders around. -->
	{#if chars}<span class="sizer" aria-hidden="true">{'0'.repeat(chars)}</span>{/if}
	{#if Icon}<span class="start"><Icon /></span>{/if}
	<input bind:value bind:this={ref} aria-invalid={invalid || undefined} {...rest} />
	{#if end}<span class="end">{@render end()}</span>{/if}
</div>

<style>
	.input {
		--pad-start: var(--field-inset);
		--pad-end: var(--field-inset);
		/* How far what is drawn at the end sits from the field's edge. */
		--end-inset: var(--space-1);
		/* As tall as what is drawn at the end may be, as far from the top and bottom as from the end. */
		--end-height: calc(var(--control-height) - 2 * var(--end-inset));
		position: relative;
		/* Narrower than a field's own width, when its place is. */
		min-width: 0;
	}

	input {
		width: 100%;
		height: var(--control-height);
		padding: var(--space-2) var(--pad-end) var(--space-2) var(--pad-start);
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
		background: var(--color-bg);
		color: var(--color-text);
		font: inherit;
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		text-overflow: ellipsis;

		&::placeholder {
			color: var(--color-muted);
		}
		&:disabled {
			opacity: var(--opacity-dim);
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

	/* The field and its sizer share one cell, which the sizer's digits size: the field takes
	   none of its own (a size each browser measures its way), only the cell's. */
	.chars {
		display: grid;

		input,
		.sizer {
			grid-area: 1 / 1;
		}
		input {
			width: 0;
			min-width: 100%;
		}
	}
	.sizer {
		height: 0;
		padding-inline: var(--pad-start) var(--pad-end);
		border-inline: 1px solid transparent;
		overflow: hidden;
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		white-space: pre;
		visibility: hidden;
	}

	.with-icon {
		--pad-start: calc(var(--field-inset) + var(--icon-size) + var(--space-2));
	}
	/* --end-room: what the end's content needs after the text, one small button by default. */
	.with-end {
		--pad-end: var(--end-room, var(--space-10));
	}

	.start,
	.end {
		position: absolute;
		top: 50%;
		display: inline-flex;
		translate: 0 -50%;
	}
	.start {
		left: var(--field-inset);
		color: var(--color-muted);
		font-size: var(--icon-size);
		pointer-events: none;
	}
	.end {
		right: var(--end-inset);
	}
</style>
