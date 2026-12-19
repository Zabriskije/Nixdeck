<script lang="ts">
	import type { SystemInfo } from '#lib/api.ts';
	import InfoCard, { type Fact } from '#lib/components/InfoCard.svelte';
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
		UptimeIcon
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { enginesNotice } from '#lib/reasons.ts';
	import { now } from '#lib/now.svelte.ts';

	let { info }: { info: SystemInfo } = $props();

	const system = $derived(live.stats?.system);
	const since = (iso: string) => (now.current - Date.parse(iso)) / 1000;
	const date = (iso: string) =>
		new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });

	const facts = $derived(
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
		].filter((f) => Boolean(f.value)) as Fact[]
	);
</script>

<InfoCard title={info.hostname} {facts} notices={[enginesNotice(live.stats?.engines)]} />
