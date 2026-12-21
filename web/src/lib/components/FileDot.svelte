<!-- A file of the folder's state as a dot: its container's, or the worst of its containers' with
     how many run when not all do (unless count is off: then the group's mark says it); a ring when
     the system has none of them. -->
<script lang="ts">
	import type { FolderFile } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { unitState } from '#lib/units.ts';
	import StatusDot from './StatusDot.svelte';
	import Tooltip from './Tooltip.svelte';
	import GroupCount from './GroupCount.svelte';
	import UnitDot from './UnitDot.svelte';

	let { file, size, count = true }: { file: FolderFile; size?: string; count?: boolean } = $props();

	const units = $derived([...live.units.values()].filter((u) => file.units.includes(u.name)));
	const order = ['crit', 'warn', 'idle', 'good'] as const;
	const worst = $derived(
		order.find((s) => units.some((u) => unitState(u, live.stats?.health?.[u.name]) === s)) ?? 'idle'
	);
	const running = $derived(units.filter((u) => u.active === 'active').length);
	const unhealthy = $derived(
		units.filter(
			(u) => u.active === 'active' && live.stats?.health?.[u.name]?.status === 'unhealthy'
		).length
	);
</script>

{#if units.length === 1}
	<UnitDot unit={units[0]} {size} />
{:else if units.length}
	<Tooltip text="{running} of {units.length} running{unhealthy ? `, ${unhealthy} unhealthy` : ''}">
		<span class="dot">
			<StatusDot state={worst} {size} />
			{#if count}<GroupCount {file} />{/if}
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
		gap: var(--space-1-5);
	}
</style>
