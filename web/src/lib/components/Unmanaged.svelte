<!-- After a container's name, when the app has a folder for the files: why it may not change the
     container's state, declared outside the folder or in a file it cannot read. -->
<script lang="ts">
	import { files } from '#lib/files.svelte.ts';
	import { UnmanagedIcon } from '#lib/icons.ts';
	import { outside, unmanaged } from '#lib/reasons.ts';
	import Notice from './Notice.svelte';
	import Tooltip from './Tooltip.svelte';

	let { name }: { name: string } = $props();
	files.load();

	const file = $derived(files.fileOf(name));
</script>

{#if files.outside(name)}
	<Tooltip text={outside}>
		<span class="unmanaged" role="img" aria-label="Not managed"><UnmanagedIcon /></span>
	</Tooltip>
{:else if file?.built && file.unmanaged}
	<Notice tone="file" text={unmanaged(file.unmanaged)} />
{/if}

<style>
	.unmanaged {
		display: inline-flex;
		color: var(--color-muted);
		font-size: var(--mark-icon);
	}
</style>
