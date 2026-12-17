<!-- How many of a file's containers run, when not all do. Cut to its digits' height, so it
     centers beside icons as they do. -->
<script lang="ts">
	import type { FolderFile } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';

	let { file }: { file: Pick<FolderFile, 'units'> } = $props();

	const units = $derived([...live.units.values()].filter((u) => file.units.includes(u.name)));
	const running = $derived(units.filter((u) => u.active === 'active').length);
</script>

{#if units.length > 1 && running < units.length}
	<span class="count tabular trim-text">{running}/{units.length}</span>
{/if}

<style>
	.count {
		color: var(--color-muted);
		font-size: var(--count-size, 0.75rem);
		font-weight: 500;
	}
</style>
