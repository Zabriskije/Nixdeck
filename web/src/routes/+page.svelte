<script lang="ts">
	import { systemInfo } from '#lib/api.ts';
	import { decimal, percent, rate, bytes } from '#lib/format.ts';
	import {
		ContainerIcon,
		CpuIcon,
		DiskIcon,
		DiskIoIcon,
		MemoryIcon,
		NetIcon,
		SystemIcon,
		TempIcon
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import InfoBar from './InfoBar.svelte';
	import ContainersTable from './ContainersTable.svelte';
	import UsageCard, { type Stat } from './UsageCard.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});
	const info = systemInfo();

	const io = (a: string, b: string, flow?: { in: number; out: number }) =>
		flow ? `${a} ${rate(flow.in)} · ${b} ${rate(flow.out)}` : undefined;
	const total = (flow?: { in: number; out: number }) => (flow ? rate(flow.in + flow.out) : '–');

	const system = $derived.by((): Stat[] => {
		const s = live.stats?.system;
		if (!s) return [];
		const memory = (s.memory / s.memoryTotal) * 100;
		const disk = (s.diskUsed / s.diskTotal) * 100;
		const stats: Stat[] = [
			{ icon: CpuIcon, label: 'CPU', value: percent(s.cpu), share: s.cpu },
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: percent(memory),
				share: memory,
				detail: `${bytes(s.memory)} / ${bytes(s.memoryTotal)}`
			},
			{ icon: DiskIoIcon, label: 'Disk I/O', value: total(s.disk), detail: io('R', 'W', s.disk) },
			{ icon: NetIcon, label: 'Network', value: total(s.net), detail: io('↓', '↑', s.net) },
			{
				icon: DiskIcon,
				label: 'Disk Usage',
				value: percent(disk),
				share: disk,
				detail: `${bytes(s.diskUsed)} / ${bytes(s.diskTotal)}`
			}
		];
		if (s.temp !== undefined) {
			stats.push({ icon: TempIcon, label: 'Temperature', value: `${decimal(s.temp)} °C` });
		}
		return stats;
	});

	const containers = $derived.by((): Stat[] => {
		const c = live.stats?.containers;
		const totalMemory = live.stats?.system.memoryTotal;
		if (!c || !totalMemory) return [];
		const memory = (c.memory / totalMemory) * 100;
		return [
			{ icon: CpuIcon, label: 'CPU', value: percent(c.cpu), share: c.cpu },
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: bytes(c.memory),
				share: memory,
				detail: `${percent(memory)} of ${bytes(totalMemory)}`
			},
			{ icon: DiskIoIcon, label: 'Disk I/O', value: total(c.disk), detail: io('R', 'W', c.disk) },
			{ icon: NetIcon, label: 'Network', value: total(c.net), detail: io('↓', '↑', c.net) },
			{
				icon: ContainerIcon,
				label: 'Running',
				value: `${c.running} / ${c.total}`,
				detail: c.running < c.total ? `${c.total - c.running} stopped` : 'All running'
			}
		];
	});
</script>

<svelte:head><title>{meta.name}</title></svelte:head>

<main>
	{#await info then info}
		{#if info}<InfoBar {info} />{/if}
	{/await}
	{#if system.length}<UsageCard title="System" icon={SystemIcon} stats={system} />{/if}
	{#if containers.length}<UsageCard
			title="Containers"
			icon={ContainerIcon}
			stats={containers}
		/>{/if}
	<ContainersTable />
</main>

<style>
	main {
		display: grid;
		gap: 1rem;
		margin-bottom: 3.5rem;
	}
</style>
