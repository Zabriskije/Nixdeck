<!-- After a group's name: that it is one, with its containers named in the tooltip, and how many
     run when not all do. Sized from the state's dot on its line, like the dots after a name. -->
<script lang="ts">
	import type { FolderFile } from '#lib/api.ts';
	import { ContainerMultiIcon } from '#lib/icons.ts';
	import GroupCount from './GroupCount.svelte';
	import Tooltip from './Tooltip.svelte';

	let { file, size = '0.5rem' }: { file: Pick<FolderFile, 'containers' | 'units'>; size?: string } =
		$props();
</script>

<span class="mark" style:--size={size}>
	<Tooltip text="Group: {file.containers.map((c) => `\`${c}\``).join(', ')}">
		<span class="group" role="img" aria-label="Group"><ContainerMultiIcon /></span>
	</Tooltip>
	<GroupCount {file} />
</span>

<style>
	.mark {
		display: inline-flex;
		align-items: center;
		/* 0.5rem, 0.875rem and 0.75rem beside a 0.5rem dot, as on a container's row. */
		gap: var(--size);
		--count-size: calc(var(--size) * 1.5);
	}

	.group {
		display: inline-flex;
		color: var(--color-muted);
		font-size: calc(var(--size) * 1.75);
	}
</style>
