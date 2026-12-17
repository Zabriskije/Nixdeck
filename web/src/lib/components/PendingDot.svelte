<!-- A file changed and not applied yet: smaller than the state's dot beside it, whose size it is
     given. With end, it goes to the end of its line. -->
<script lang="ts">
	import Tooltip from './Tooltip.svelte';

	let { size = '0.5rem', end = false }: { size?: string; end?: boolean } = $props();
</script>

<Tooltip text="Changed, not applied yet">
	<span class="pending" class:end style:--size={size} role="img" aria-label="Changed"></span>
</Tooltip>

<style>
	.pending {
		display: block;
		flex-shrink: 0;
		width: calc(var(--size) * 0.75);
		height: calc(var(--size) * 0.75);
		border-radius: var(--radius-full);
		background: var(--color-warn);
	}

	.end {
		margin-inline-start: auto;
	}
</style>
