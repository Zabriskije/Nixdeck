<!-- A log's lines in a box that scrolls: it stays at the newest line until scrolled up, and again
     once scrolled back down. Its padding below is the card's, inside the box, so the last line can
     end at its baseline (trim-text-end) without its letters below the baseline making it scroll. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		box = $bindable(),
		following = $bindable(true),
		onscroll,
		class: className = '',
		children
	}: {
		box?: HTMLElement;
		/** Set it to go back to the newest line. */
		following?: boolean;
		onscroll?: () => void;
		class?: string;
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

<div class="log-lines {className}" bind:this={box} onscroll={scrolled} role="log">
	{@render children()}
</div>

<style>
	.log-lines {
		padding-bottom: var(--card-padding);
		overflow: auto;
		color: var(--color-code-text);
		font-family: var(--font-mono);
		font-size: 0.8125rem;
		line-height: 1.25rem;
	}
</style>
