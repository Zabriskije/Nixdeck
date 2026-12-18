<script lang="ts">
	import type { Snippet } from 'svelte';
	import CodeText from './CodeText.svelte';

	/**
	 * Shows text over the trigger while a mouse is over it, a finger holds it or the keyboard focuses
	 * it (not a click or a tap, which would leave it open). The bubble lives in the top layer,
	 * so no scrolling box clips it, and moves below or sideways when there is no room above.
	 */
	let {
		text,
		whole,
		children
	}: {
		/** Names between backticks show as code. */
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

	// Set when a finger held the trigger long enough to show the text: letting go then is no tap.
	let held = false;

	function show(delay = 150, then?: () => void) {
		clearTimeout(timer);
		const cut = trigger?.querySelector('.ellipsis');
		shown = whole && cut && cut.scrollWidth > cut.clientWidth ? whole : text;
		if (!shown) return;
		timer = setTimeout(() => {
			if (bubble) bubble.style.width = '';
			bubble?.showPopover();
			fit();
			then?.();
		}, delay);
	}

	/** Narrows the bubble to its widest line: text that wraps leaves it as wide as it may be. */
	function fit() {
		if (!bubble?.matches(':popover-open')) return;
		const range = document.createRange();
		range.selectNodeContents(bubble);
		const rects = [...range.getClientRects()];
		if (!rects.length) return;
		// Measured as drawn: scaled while it opens.
		const scale = bubble.getBoundingClientRect().width / bubble.offsetWidth;
		const line =
			(Math.max(...rects.map((r) => r.right)) - Math.min(...rects.map((r) => r.left))) / scale;
		const s = getComputedStyle(bubble);
		const edges = ['paddingLeft', 'paddingRight', 'borderLeftWidth', 'borderRightWidth'] as const;
		bubble.style.width = `${Math.ceil(line + edges.reduce((sum, k) => sum + parseFloat(s[k]), 0))}px`;
	}

	function hide() {
		clearTimeout(timer);
		if (bubble?.matches(':popover-open')) bubble.hidePopover();
	}

	const mouse = (e: PointerEvent) => e.pointerType === 'mouse';

	function onpointerenter(e: PointerEvent) {
		if (mouse(e)) show();
	}

	function onpointerdown(e: PointerEvent) {
		held = false;
		if (!mouse(e)) show(500, () => (held = true));
	}

	function onpointerup(e: PointerEvent) {
		if (!mouse(e)) hide();
	}

	function onclickcapture(e: MouseEvent) {
		if (!held) return;
		held = false;
		e.preventDefault();
		e.stopPropagation();
	}

	function onfocusin(e: FocusEvent) {
		if ((e.target as Element).matches(':focus-visible')) show();
	}
</script>

{#if text || whole}
	<!-- Pointer events, not mouse ones: they also reach a disabled button inside. -->
	<span
		bind:this={trigger}
		class="trigger"
		style:anchor-name="--tooltip-{id}"
		aria-describedby="tooltip-{id}"
		{onpointerenter}
		onpointerleave={hide}
		{onpointerdown}
		{onpointerup}
		onpointercancel={hide}
		{onclickcapture}
		{onfocusin}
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
		style:position-anchor="--tooltip-{id}"><CodeText text={shown ?? text ?? ''} /></span
	>
{:else}
	{@render children()}
{/if}

<style>
	.trigger {
		display: inline-flex;
		min-width: 0;
		/* Held, a link would open its preview instead. */
		-webkit-touch-callout: none;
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
		/* A long name without spaces breaks rather than spill out. */
		overflow-wrap: anywhere;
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
