<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { ms } from '#lib/motion.ts';
	import type { Snippet } from 'svelte';
	import CodeText from './CodeText.svelte';

	/**
	 * Shows text over the trigger while a mouse is over it or the keyboard focuses it. A finger's tap
	 * opens it and closes it, unless it lands on a button or a link, which keep their action. The
	 * bubble lives in the top layer, so no scrolling box clips it, and moves below or sideways when
	 * there is no room above.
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

	function show(wait = ms('--delay-tooltip')) {
		clearTimeout(timer);
		const cut = trigger?.querySelector('.ellipsis');
		shown = whole && cut && cut.scrollWidth > cut.clientWidth ? whole : text;
		if (!shown) return;
		timer = setTimeout(() => {
			if (bubble) bubble.style.width = '';
			bubble?.showPopover();
			fit();
			// Whatever else misses its end, scrolling, a tap elsewhere or another page closes it.
			addEventListener('scroll', scrolled, { capture: true, passive: true });
			addEventListener('pointerdown', away, { capture: true });
		}, wait);
	}

	/** Only what moves the trigger: a box that scrolls elsewhere, as a log that follows, leaves it. */
	function scrolled(e: Event) {
		if (!(e.target instanceof Element) || e.target.contains(trigger ?? null)) hide();
	}

	function away(e: PointerEvent) {
		if (!trigger?.contains(e.target as Node)) hide();
	}

	/** Narrows the bubble to its widest line: text that wraps leaves it as wide as it may be. */
	function fit() {
		if (!bubble?.matches(':popover-open')) return;
		const range = document.createRange();
		range.selectNodeContents(bubble);
		const rects = [...range.getClientRects()];
		if (!rects.length) return;
		const line = Math.max(...rects.map((r) => r.right)) - Math.min(...rects.map((r) => r.left));
		const s = getComputedStyle(bubble);
		const edges = ['paddingLeft', 'paddingRight', 'borderLeftWidth', 'borderRightWidth'] as const;
		bubble.style.width = `${Math.ceil(line + edges.reduce((sum, k) => sum + parseFloat(s[k]), 0))}px`;
	}

	function hide() {
		clearTimeout(timer);
		removeEventListener('scroll', scrolled, { capture: true });
		removeEventListener('pointerdown', away, { capture: true });
		if (bubble?.matches(':popover-open')) bubble.hidePopover();
	}

	afterNavigate(hide);
	$effect(() => hide);

	/** A real mouse: a phone makes one up after its link preview, and it never leaves. */
	function onpointerenter(e: PointerEvent) {
		if (e.pointerType === 'mouse' && matchMedia('(any-hover: hover)').matches) show();
	}

	// A finger leaves the trigger on every tap: its own tap closes the bubble, not the leaving.
	let finger = false;

	function onpointerdown(e: PointerEvent) {
		finger = e.pointerType === 'touch';
	}

	/** A finger's tap toggles it, and marks the click as used: a clickable row around leaves it. */
	function onclick(e: MouseEvent) {
		if (!finger || (e.target as Element).closest('button, a, input, select, textarea, label'))
			return;
		finger = false;
		e.preventDefault();
		if (bubble?.matches(':popover-open')) hide();
		else show(0);
	}

	function onfocusin(e: FocusEvent) {
		if ((e.target as Element).matches(':focus-visible')) show();
	}
</script>

{#if text || whole}
	<!-- Pointer events, not mouse ones: they also reach a disabled button inside. The bubble right
	     after it: a space between would show in a line of text. -->
	<span
		bind:this={trigger}
		class="trigger"
		style:anchor-name="--tooltip-{id}"
		aria-describedby="tooltip-{id}"
		{onpointerenter}
		{onpointerdown}
		{onclick}
		onpointerleave={(e) => e.pointerType !== 'touch' && hide()}
		onpointercancel={hide}
		{onfocusin}
		onfocusout={hide}
		role="presentation"
	>
		{@render children()}
	</span><span
		bind:this={bubble}
		class="popover bubble"
		id="tooltip-{id}"
		role="tooltip"
		popover="manual"
		style:position-anchor="--tooltip-{id}"
	>
		<CodeText text={shown ?? text ?? ''} />
	</span>
{:else}
	{@render children()}
{/if}

<style>
	.trigger {
		display: inline-flex;
		min-width: 0;
	}

	.bubble {
		font-variant-numeric: normal;
		inset: auto;
		position-area: top;
		position-try-fallbacks:
			top span-left,
			top span-right,
			bottom,
			bottom span-left,
			bottom span-right;
		width: max-content;
		max-width: var(--width-xs);
		/* stylelint-disable-next-line nixdeck/margin-from-parent -- the gap to its anchor, on whichever side it goes */
		margin: var(--space-2);
		padding: var(--space-1-5) var(--space-3);
		font-size: var(--text-sm);
		font-weight: 400;
		line-height: var(--leading-sm);
		text-wrap: balance;
		/* A long name without spaces breaks rather than spill out. */
		overflow-wrap: anywhere;
		pointer-events: none;
	}
</style>
