<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * Shows text over the trigger while it is hovered or focused. The bubble lives in the top layer,
	 * so no scrolling box clips it, and moves below or sideways when there is no room above.
	 */
	let {
		text,
		whole,
		children
	}: {
		text?: string;
		/** Shown instead while the trigger's text is cut short (an .ellipsis in it), with it whole. */
		whole?: string;
		children: Snippet;
	} = $props();

	const id = $props.id();
	let bubble = $state<HTMLElement>();
	let trigger = $state<HTMLElement>();
	let timer: ReturnType<typeof setTimeout> | undefined;
	let shown = $state<string>();

	function show() {
		clearTimeout(timer);
		const cut = trigger?.querySelector('.ellipsis');
		shown = whole && cut && cut.scrollWidth > cut.clientWidth ? whole : text;
		if (!shown) return;
		timer = setTimeout(() => bubble?.showPopover(), 150);
	}

	function hide() {
		clearTimeout(timer);
		if (bubble?.matches(':popover-open')) bubble.hidePopover();
	}
</script>

{#if text || whole}
	<!-- Pointer events, not mouse ones: they also reach a disabled button inside. -->
	<span
		bind:this={trigger}
		class="trigger"
		style:anchor-name="--tooltip-{id}"
		aria-describedby="tooltip-{id}"
		onpointerenter={show}
		onpointerleave={hide}
		onfocusin={show}
		onfocusout={hide}
		role="presentation"
	>
		{@render children()}
	</span>
	<span
		bind:this={bubble}
		class="bubble"
		id="tooltip-{id}"
		role="tooltip"
		popover="manual"
		style:position-anchor="--tooltip-{id}">{shown ?? text}</span
	>
{:else}
	{@render children()}
{/if}

<style>
	.trigger {
		display: inline-flex;
		min-width: 0;
	}

	.bubble {
		inset: auto;
		position-area: top;
		position-try-fallbacks:
			top span-left,
			top span-right,
			bottom,
			bottom span-left,
			bottom span-right;
		width: max-content;
		max-width: 20rem;
		margin: 0.5rem;
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
		background: var(--color-popover);
		color: var(--color-text);
		font-size: 0.875rem;
		font-weight: 400;
		line-height: 1.25rem;
		text-wrap: balance;
		pointer-events: none;
		opacity: 0;
		scale: 0.95;
		transition:
			opacity 120ms,
			scale 120ms,
			display 120ms allow-discrete,
			overlay 120ms allow-discrete;

		&:popover-open {
			opacity: 1;
			scale: 1;

			@starting-style {
				opacity: 0;
				scale: 0.95;
			}
		}
	}
</style>
