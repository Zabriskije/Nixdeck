<!-- After a container's name, when the app has a folder for the files: why it may not change the
     container's state, declared outside the folder or in a file it cannot read. -->
<script lang="ts">
	import { files } from '#lib/files.svelte.ts';
	import { UnmanagedIcon } from '#lib/icons.ts';
	import { outside, unmanaged } from '#lib/reasons.ts';
	import Notice from './Notice.svelte';
	import Tooltip from './Tooltip.svelte';

	/** size: the state's dot's on its line, which the icon is sized from. */
	let { name, size = '0.5rem' }: { name: string; size?: string } = $props();
	files.load();

	const file = $derived(files.fileOf(name));
</script>

{#if files.outside(name)}
	<Tooltip text={outside}>
		<span class="unmanaged" style:--size={size} role="img" aria-label="Not managed"
			><UnmanagedIcon /></span
		>
	</Tooltip>
{:else if file?.built && file.unmanaged}
	<Notice text={unmanaged(file.unmanaged)} {size} />
{/if}

<style>
	.unmanaged {
		display: inline-flex;
		color: var(--color-muted);
		font-size: calc(var(--size) * 1.75);
	}
</style>
