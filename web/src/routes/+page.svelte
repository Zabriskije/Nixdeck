<script lang="ts">
	import { flow, systemInfo, type Point, type Usage } from '#lib/api.ts';
	import type { Series } from '#lib/components/Chart.svelte';
	import { bytes, decimal, none, orNone, percent, rate } from '#lib/format.ts';
	import { CpuIcon, DiskIoIcon, MemoryIcon, NetIcon, TempIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { files } from '#lib/files.svelte.ts';
	import { displayName, groupActive, groupName } from '#lib/units.ts';
	import ContainersTable from './ContainersTable.svelte';
	import InfoBar from './InfoBar.svelte';
	import UsageCard, { type Stat } from '#lib/components/UsageCard.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});
	const info = systemInfo();
	files.load();

	const color = (n: number) => `var(--color-chart-${n})`;

	const times = $derived(live.history.map((p) => p.t));
	/** Every container in the last hour, running or not. */
	const seen = $derived([
		...new Set(
			live.history.flatMap((p) => [...Object.keys(p.units ?? {}), ...Object.keys(p.states ?? {})])
		)
	]);

	/** The charts' parts: a group the app manages as one, its containers' sum; a container alone. */
	const parts = $derived.by(() => {
		const groups = files.groups.filter((g) => g.units.some((u) => seen.includes(u)));
		const grouped = new Set(groups.flatMap((g) => g.units));
		return [
			...groups.map((g) => ({ label: groupName(`${g.group}.target`), units: g.units })),
			...seen
				.filter((name) => !grouped.has(name))
				.map((name) => ({ label: displayName({ name }), units: [name] }))
		];
	});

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
			stack: parts.map(({ label, units }): Series => ({
				label,
				values: h.map((p) => {
					const known = units.map((name) => p.units?.[name]).filter((u) => u !== undefined);
					const values = known.map((u) => get(u, undefined)).filter((v) => v !== undefined);
					return values.length ? values.reduce((a, b) => a + b, 0) : undefined;
				}),
				color: color(n),
				off: h.map((p) => {
					if (units.some((name) => p.units?.[name])) return;
					const states = units.flatMap((name) => p.states?.[name] ?? []);
					if (!states.length) return;
					return groupActive(states.map((active) => ({ active }))) === 'failed' ? 'failed' : 'off';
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
				chart: chart((u, x) => (x?.includes('cpu') ? undefined : u.cpu), percent, 1, 100)
			},
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: unknown('memory') ? none : bytes(s.memory),
				detail: `Containers ${bytes(c.memory)}`,
				chart: chart(
					(u, x) => (x?.includes('memory') ? undefined : u.memory),
					bytes,
					2,
					s.memoryTotal
				)
			},
			{
				icon: DiskIoIcon,
				label: 'Disk',
				value: orNone(flow(s.disk), rate),
				detail: `Containers ${orNone(flow(c.disk), rate)}`,
				chart: chart((u) => flow(u.disk), rate, 3)
			},
			{
				icon: NetIcon,
				label: 'Network',
				value: orNone(flow(s.net), rate),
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
			stats.push({
				icon: TempIcon,
				label: 'Temperature',
				value: `${decimal(s.temp)} °C`,
				detail: s.tempLimit === undefined ? undefined : `Limit ${decimal(s.tempLimit)} °C`,
				chart: {
					series: [{ label: 'Temperature', values: h.map((p) => p.temp), color: color(5) }],
					format: (t) => `${decimal(t)} °C`,
					min: 0,
					floor: s.tempLimit ?? 100
				}
			});
		}
		return stats;
	});
</script>

<svelte:head><title>{meta.name}</title></svelte:head>

<main class="page">
	{#await info then info}
		{#if info}<InfoBar {info} />{/if}
	{/await}
	{#if system.length}<UsageCard label="System" stats={system} {times} />{/if}
	<ContainersTable />
</main>
