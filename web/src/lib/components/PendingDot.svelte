<!-- A file changed, new or deleted, and not applied yet: smaller than the state's dot beside it, whose
     size it is given. With end, it goes to the end of its line. -->
<script lang="ts">
	import Tooltip from './Tooltip.svelte';

	let {
		size = '0.5rem',
		end = false,
		deleted = false,
		created = false
	}: { size?: string; end?: boolean; deleted?: boolean; created?: boolean } = $props();

	const what = $derived(deleted ? 'Deleted' : created ? 'New' : 'Changed');
</script>

<Tooltip text={`${what}, not applied yet`}>
	<span class="pending" class:end class:deleted style:--size={size} role="img" aria-label={what}
	></span>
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

	.deleted {
		background: var(--color-crit);
	}

	.end {
		margin-inline-start: auto;
	}
</style>
