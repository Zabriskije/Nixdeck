<!-- A log's lines in a box that scrolls: it stays at the newest line until scrolled up, and again
     once scrolled back down. Its padding below is the card's, inside the box, so the last line (a
     .line) ends at its baseline without its letters below the baseline making it scroll.
     The pill floats over the top of the box, for what has scrolled away above. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		box = $bindable(),
		following = $bindable(true),
		onscroll,
		class: className = '',
		pill,
		children
	}: {
		box?: HTMLElement;
		/** Set it to go back to the newest line. */
		following?: boolean;
		onscroll?: () => void;
		class?: string;
		/** Shown over the top while set. */
		pill?: Snippet;
		children: Snippet;
	} = $props();

	const bottom = () => box && (box.scrollTop = box.scrollHeight);

	$effect(() => {
		if (following) bottom();
	});

	// Lines come in as the DOM changes, not through a prop: follow them there.
	$effect(() => {
		if (!box) return;
		const watch = new MutationObserver(() => following && bottom());
		watch.observe(box, { childList: true, subtree: true, characterData: true });
		return () => watch.disconnect();
	});

	function scrolled() {
		if (!box) return;
		following = box.scrollHeight - box.scrollTop - box.clientHeight < 24;
		onscroll?.();
	}
</script>

<div class="log-lines-frame">
	<div class="log-lines {className}" bind:this={box} onscroll={scrolled} role="log">
		{@render children()}
	</div>
	{#if pill}<span class="pill pill-text log-pill" aria-hidden="true">{@render pill()}</span>{/if}
</div>

<style>
	.log-lines-frame {
		display: grid;
		position: relative;
		min-height: 0;
	}

	.log-lines {
		padding-bottom: var(--card-padding);
		overflow: auto;
		/* Who adds lines above keeps the ones in view in place: the browser would move them again. */
		overflow-anchor: none;
		color: var(--color-code-text);
		font-family: var(--font-mono);
		font-size: var(--text-mono);
		line-height: var(--leading-mono);
	}

	/* A line laid out in parts trims each of them, and what they hold. */
	.log-lines > :global(.line:last-child),
	.log-lines > :global(.line:last-child *) {
		text-box: trim-end cap alphabetic;
	}

	.log-pill {
		display: inline-flex;
		position: absolute;
		top: var(--space-2);
		inset-inline-start: calc(var(--card-padding) - var(--space-2) - var(--space-px));
		z-index: 1;
		align-items: center;
		gap: var(--space-1-5);
	}
</style>
