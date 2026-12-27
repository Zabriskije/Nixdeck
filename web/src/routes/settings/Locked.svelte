<!-- Says that something is set in the NixOS configuration, after a lock: names between backticks show
     as code. -->
<script lang="ts">
	import CodeText from '#lib/components/CodeText.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { LockIcon } from '#lib/icons.ts';

	let { text, more }: { text: string; /** In its tooltip. */ more?: string } = $props();
</script>

<Tooltip text={more}>
	<span class="locked description">
		<span class="mark"><LockIcon /></span>
		<span><CodeText {text} /></span>
	</span>
</Tooltip>

<style>
	.locked {
		display: inline-flex;
		align-items: start;
		gap: var(--space-1-5);
	}

	/* As tall as a line, so it stays on the first when the text wraps. */
	.mark {
		display: inline-flex;
		align-items: center;
		height: var(--leading-sm);
		font-size: var(--mark-icon);
	}
</style>
