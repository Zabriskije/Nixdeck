<!-- A file of the folder's state as a dot: its container's, or the worst of its containers' with
     how many run when not all do; a ring when the system has none of them. -->
<script lang="ts">
	import type { FolderFile } from '#lib/api.ts';
	import { files } from '#lib/files.svelte.ts';
	import { live } from '#lib/live.svelte.ts';
	import { unitState } from '#lib/units.ts';
	import StatusDot from './StatusDot.svelte';
	import Tooltip from './Tooltip.svelte';
	import UnitDot from './UnitDot.svelte';

	let { file, size }: { file: FolderFile; size?: string } = $props();

	const units = $derived([...live.units.values()].filter((u) => files.of(u.name) === file.path));
	const order = ['crit', 'warn', 'idle', 'good'] as const;
	const worst = $derived(order.find((s) => units.some((u) => unitState(u) === s)) ?? 'idle');
	const running = $derived(units.filter((u) => u.active === 'active').length);
</script>

{#if units.length === 1}
	<UnitDot unit={units[0]} {size} />
{:else if units.length}
	<Tooltip text="{running} of {units.length} running">
		<span class="dot">
			<StatusDot state={worst} {size} />
			{#if running < units.length}<span class="count tabular">{running}/{units.length}</span>{/if}
		</span>
	</Tooltip>
{:else}
	<Tooltip text={file.state === 'disabled' ? 'Not in the system' : 'Not in the system yet'}>
		<span class="dot"><StatusDot state="idle" {size} hollow /></span>
	</Tooltip>
{/if}

<style>
	.dot {
		display: inline-flex;
		align-items: center;
		gap: 0.375rem;
	}

	.count {
		color: var(--color-muted);
		font-size: 0.75rem;
		font-weight: 500;
	}
</style>
