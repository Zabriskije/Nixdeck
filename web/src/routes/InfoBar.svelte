<script lang="ts">
	import type { SystemInfo } from '#lib/api.ts';
	import Card from '#lib/components/Card.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { bytes, duration } from '#lib/format.ts';
	import {
		CpuIcon,
		DiskIcon,
		GenerationIcon,
		GpuIcon,
		LockIcon,
		MemoryIcon,
		NixosIcon,
		RebuiltIcon,
		UptimeIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { now } from '#lib/now.svelte.ts';

	let { info }: { info: SystemInfo } = $props();

	const system = $derived(live.stats?.system);
	const since = (iso: string) => (now.current - Date.parse(iso)) / 1000;
	const date = (iso: string) =>
		new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });

	const items = $derived(
		[
			{ icon: NixosIcon, value: info.os, label: info.kernel && `Kernel ${info.kernel}` },
			{
				icon: CpuIcon,
				value: info.cpu,
				label: info.cores ? `${info.cores} cores / ${info.threads} threads` : undefined
			},
			{ icon: GpuIcon, value: info.gpu, label: 'GPU' },
			{
				icon: MemoryIcon,
				value: system?.memoryTotal ? bytes(system.memoryTotal) : undefined,
				label: 'Memory'
			},
			{
				icon: DiskIcon,
				value:
					system && !system.unknown?.includes('space')
						? `${bytes(system.diskUsed)} / ${bytes(system.diskTotal)}`
						: undefined,
				label: 'Disk space used'
			},
			{
				icon: GenerationIcon,
				value: info.generation && `Generation ${info.generation}`,
				label: 'NixOS generation'
			},
			{
				icon: RebuiltIcon,
				value: info.rebuilt && `Rebuilt ${duration(since(info.rebuilt))} ago`,
				label: info.rebuilt && date(info.rebuilt)
			},
			{
				icon: LockIcon,
				value: info.nixpkgs && `Nixpkgs ${duration(since(info.nixpkgs))} old`,
				label: info.nixpkgs && `Nixpkgs from ${date(info.nixpkgs)}`
			},
			{ icon: UptimeIcon, value: duration(since(info.boot)), label: 'Uptime' }
		].filter((i): i is { icon: IconComponent; value: string; label: string | undefined } =>
			Boolean(i.value)
		)
	);
</script>

<Card class="info-bar">
	<h1>{info.hostname}</h1>
	<div class="row">
		{#each items as item, i (item.icon)}
			{#if i > 0}<span class="separator"></span>{/if}
			<Tooltip text={item.label}>
				<span class="item"><item.icon />{item.value}</span>
			</Tooltip>
		{/each}
	</div>
</Card>

<style>
	:global(.info-bar) {
		padding: 1rem 1.5rem 1.25rem;
	}

	h1 {
		margin-bottom: 0.375rem;
		font-size: 1.6rem;
		font-weight: 600;
		line-height: 2rem;
	}

	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		margin-top: 0.25rem;
		font-size: 0.875rem;
		line-height: 1.25rem;
		white-space: nowrap;
		opacity: 0.9;
	}

	.item {
		display: flex;
		align-items: center;
		gap: 0.375rem;

		:global(.icon) {
			font-size: 1rem;
		}
	}

	.separator {
		width: 1px;
		height: 1rem;
		background: color-mix(in srgb, var(--color-primary) 30%, transparent);
	}
</style>
