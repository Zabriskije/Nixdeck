<script lang="ts">
	import { systemInfo, type IO, type Point, type Usage } from '#lib/api.ts';
	import { decimal, percent, rate, bytes } from '#lib/format.ts';
	import {
		ContainerIcon,
		CpuIcon,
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

	const times = $derived(live.history.map((p) => p.t));
	const color = (n: number) => `var(--color-chart-${n})`;

	/** The charts both cards share: CPU, memory, disk and network over the last hour. */
	function charts(of: (p: Point) => Usage) {
		const h = live.history;
		const flow = (
			label: string,
			get: (u: Usage) => IO | undefined,
			which: 'in' | 'out',
			n: number
		) => ({
			label,
			values: h.map((p) => get(of(p))?.[which]),
			color: color(n)
		});
		return {
			cpu: {
				series: [{ label: 'CPU', values: h.map((p) => of(p).cpu), color: color(1) }],
				format: percent,
				floor: 10
			},
			memory: {
				series: [{ label: 'Memory', values: h.map((p) => of(p).memory), color: color(2) }],
				format: bytes
			},
			disk: {
				series: [flow('Read', (u) => u.disk, 'in', 1), flow('Write', (u) => u.disk, 'out', 3)],
				format: rate
			},
			net: {
				series: [flow('Received', (u) => u.net, 'in', 1), flow('Sent', (u) => u.net, 'out', 3)],
				format: rate
			}
		};
	}

	const system = $derived.by((): Stat[] => {
		const s = live.stats?.system;
		if (!s) return [];
		const memory = (s.memory / s.memoryTotal) * 100;
		const chart = charts((p) => p.system);
		const stats: Stat[] = [
			{ icon: CpuIcon, label: 'CPU', value: percent(s.cpu), chart: chart.cpu },
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: percent(memory),
				detail: `${bytes(s.memory)} / ${bytes(s.memoryTotal)}`,
				chart: chart.memory
			},
			{
				icon: DiskIoIcon,
				label: 'Disk',
				value: total(s.disk),
				detail: io('R', 'W', s.disk),
				chart: chart.disk
			},
			{
				icon: NetIcon,
				label: 'Network',
				value: total(s.net),
				detail: io('↓', '↑', s.net),
				chart: chart.net
			}
		];
		if (s.temp !== undefined) {
			const temps = live.history.map((p) => p.temp);
			const known = temps.filter((t) => t !== undefined);
			stats.push({
				icon: TempIcon,
				label: 'Temperature',
				value: `${decimal(s.temp)} °C`,
				chart: {
					series: [{ label: 'Temperature', values: temps, color: color(5) }],
					format: (t) => `${decimal(t)} °C`,
					// Around the readings, not from 0, where a few degrees would not show.
					min: known.length ? Math.min(...known) - 5 : undefined,
					floor: known.length ? Math.max(...known) + 5 : undefined
				}
			});
		}
		return stats;
	});

	const containers = $derived.by((): Stat[] => {
		const c = live.stats?.containers;
		const totalMemory = live.stats?.system.memoryTotal;
		if (!c || !totalMemory) return [];
		const memory = (c.memory / totalMemory) * 100;
		const chart = charts((p) => p.containers);
		return [
			{ icon: CpuIcon, label: 'CPU', value: percent(c.cpu), chart: chart.cpu },
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: bytes(c.memory),
				detail: `${percent(memory)} of ${bytes(totalMemory)}`,
				chart: chart.memory
			},
			{
				icon: DiskIoIcon,
				label: 'Disk',
				value: total(c.disk),
				detail: io('R', 'W', c.disk),
				chart: chart.disk
			},
			{
				icon: NetIcon,
				label: 'Network',
				value: total(c.net),
				detail: io('↓', '↑', c.net),
				chart: chart.net
			},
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
	{#if system.length}<UsageCard title="System" icon={SystemIcon} stats={system} {times} />{/if}
	{#if containers.length}<UsageCard
			title="Containers"
			icon={ContainerIcon}
			stats={containers}
			{times}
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
