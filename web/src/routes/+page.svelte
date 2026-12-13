<script lang="ts">
	import { systemInfo, type Point, type Usage } from '#lib/api.ts';
	import type { Series } from '#lib/components/Chart.svelte';
	import { bytes, decimal, none, percent, rate } from '#lib/format.ts';
	import { CpuIcon, DiskIoIcon, LoadIcon, MemoryIcon, NetIcon, TempIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { displayName } from '#lib/units.ts';
	import ContainersTable from './ContainersTable.svelte';
	import InfoBar from './InfoBar.svelte';
	import UsageCard, { type Stat } from './UsageCard.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});
	const info = systemInfo();

	type Flow = { in: number; out: number } | undefined;
	const sum = (flow: Flow) => (flow ? flow.in + flow.out : undefined);
	const dash = (v: number | undefined, format: (v: number) => string) =>
		v === undefined ? none : format(v);
	const color = (n: number) => `var(--color-chart-${n})`;

	const times = $derived(live.history.map((p) => p.t));
	/** Every container in the last hour, running or not. */
	const seen = $derived([
		...new Set(
			live.history.flatMap((p) => [...Object.keys(p.units ?? {}), ...Object.keys(p.states ?? {})])
		)
	]);

	/** The machine's total of a number over the last hour, with the containers' part under it. */
	function chart(
		get: (u: Usage, unknown: Point['unknown']) => number | undefined,
		format: (v: number) => string,
		n: number,
		floor?: number
	) {
		const h = live.history;
		return {
			series: [
				{ label: 'System', values: h.map((p) => get(p.system, p.unknown)), color: color(n) }
			],
			stack: seen.map((name): Series => ({
				label: displayName({ name }),
				values: h.map((p) => {
					const u = p.units?.[name];
					return u && get(u, undefined);
				}),
				color: color(n),
				off: h.map((p) => {
					const active = p.states?.[name];
					if (active) return active === 'failed' ? 'failed' : 'off';
				})
			})),
			whole: {
				label: 'Containers',
				values: h.map((p) => get(p.containers, undefined)),
				color: color(n)
			},
			format,
			floor
		};
	}

	const system = $derived.by((): Stat[] => {
		const s = live.stats?.system;
		const c = live.stats?.containers;
		if (!s || !c) return [];
		const unknown = (what: 'cpu' | 'memory') => s.unknown?.includes(what);
		const h = live.history;
		const stats: Stat[] = [
			{
				icon: CpuIcon,
				label: 'CPU',
				value: unknown('cpu') ? none : percent(s.cpu),
				detail: `Containers ${percent(c.cpu)}`,
				chart: chart((u, x) => (x?.includes('cpu') ? undefined : u.cpu), percent, 1, 10)
			},
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: unknown('memory') ? none : bytes(s.memory),
				detail: `Containers ${bytes(c.memory)}`,
				chart: chart((u, x) => (x?.includes('memory') ? undefined : u.memory), bytes, 2)
			},
			{
				icon: DiskIoIcon,
				label: 'Disk',
				value: dash(sum(s.disk), rate),
				detail: `Containers ${dash(sum(c.disk), rate)}`,
				chart: chart((u) => sum(u.disk), rate, 3)
			},
			{
				icon: NetIcon,
				label: 'Network',
				value: dash(sum(s.net), rate),
				detail: s.net ? `↓ ${rate(s.net.in)} · ↑ ${rate(s.net.out)}` : undefined,
				chart: {
					series: [
						{ label: 'Received', values: h.map((p) => p.system.net?.in), color: color(1) },
						{ label: 'Sent', values: h.map((p) => p.system.net?.out), color: color(3) }
					],
					format: rate
				}
			}
		];
		if (s.temp !== undefined) {
			const temps = h.map((p) => p.temp);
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
		} else {
			stats.push({
				icon: LoadIcon,
				label: 'Load',
				value: dash(s.load, decimal),
				detail: 'Last minute',
				chart: {
					series: [{ label: 'Load', values: h.map((p) => p.load), color: color(4) }],
					format: decimal,
					floor: 1
				}
			});
		}
		return stats;
	});
</script>

<svelte:head><title>{meta.name}</title></svelte:head>

<main>
	{#await info then info}
		{#if info}<InfoBar {info} />{/if}
	{/await}
	{#if system.length}<UsageCard label="System" stats={system} {times} />{/if}
	<ContainersTable />
</main>

<style>
	main {
		display: grid;
		gap: 1rem;
		margin-bottom: 3.5rem;
	}
</style>
