<!-- After a group's name: that it is one, with its containers named in the tooltip, and how many
     run when not all do. As large as the marks after a name. -->
<script lang="ts">
	import type { FolderFile } from '#lib/api.ts';
	import { ContainerMultiIcon } from '#lib/icons.ts';
	import GroupCount from './GroupCount.svelte';
	import Tooltip from './Tooltip.svelte';

	let { file }: { file: Pick<FolderFile, 'containers' | 'units'> } = $props();
</script>

<span class="mark">
	<Tooltip text="Group: {file.containers.map((c) => `\`${c}\``).join(', ')}">
		<span class="group" role="img" aria-label="Group"><ContainerMultiIcon /></span>
	</Tooltip>
	<GroupCount {file} />
</span>

<style>
	.mark {
		display: inline-flex;
		align-items: center;
		gap: var(--mark-gap);
	}

	.group {
		display: inline-flex;
		color: var(--color-muted);
		font-size: var(--mark-icon);
	}
</style>
