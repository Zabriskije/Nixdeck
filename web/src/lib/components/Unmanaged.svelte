<!-- After a container's name, when the app has a folder for the files and this one is not in it. -->
<script lang="ts">
	import { files } from '#lib/files.svelte.ts';
	import { UnmanagedIcon } from '#lib/icons.ts';
	import Tooltip from './Tooltip.svelte';

	let { name }: { name: string } = $props();
	files.load();
</script>

{#if files.outside(name)}
	<Tooltip text="Not managed by Sysdeck">
		<span class="unmanaged"><UnmanagedIcon /></span>
	</Tooltip>
{/if}

<style>
	.unmanaged {
		display: inline-flex;
		color: var(--color-muted);
		font-size: 0.875rem;
	}
</style>
