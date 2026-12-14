<script lang="ts">
	import { page } from '$app/state';
	import { flow, type Usage } from '#lib/api.ts';
	import Card from '#lib/components/Card.svelte';
	import InfoCard from '#lib/components/InfoCard.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import UnitActions from '#lib/components/UnitActions.svelte';
	import UnitDot from '#lib/components/UnitDot.svelte';
	import Unmanaged from '#lib/components/Unmanaged.svelte';
	import { files } from '#lib/files.svelte.ts';
	import UsageCard, { type Stat } from '#lib/components/UsageCard.svelte';
	import { bytes, orNone, percent, rate } from '#lib/format.ts';
	import { ContainerIcon, CpuIcon, DiskIoIcon, FileIcon, MemoryIcon, NetIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { displayName, unitAt } from '#lib/units.ts';
	import LogView from './LogView.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});

	const unit = $derived(unitAt(page.params.name ?? '', live.units.values()));
	const color = (n: number) => `var(--color-chart-${n})`;
	const times = $derived(live.history.map((p) => p.t));

	const facts = $derived.by(() => {
		if (!unit) return [];
		const file = files.of(unit.name);
		return [
			{ icon: ContainerIcon, value: unit.name, label: unit.description || 'Service' },
			...(file ? [{ icon: FileIcon, value: file.split('/').pop() ?? file, label: file }] : [])
		];
	});

	const stats = $derived.by((): Stat[] => {
		if (!unit) return [];
		const name = unit.name;
		const label = displayName(unit);
		const use = live.stats?.units[name];
		const total = live.stats?.system.memoryTotal;
		const h = live.history;
		const at = (get: (u: Usage) => number | undefined) =>
			h.map((p) => {
				const u = p.units?.[name];
				return u && get(u);
			});
		const cpu = at((u) => u.cpu);
		const known = cpu.filter((v) => v !== undefined);
		return [
			{
				icon: CpuIcon,
				label: 'CPU',
				value: orNone(use?.cpu, percent),
				detail: known.length ? `Peak ${percent(Math.max(...known))}` : undefined,
				chart: {
					series: [{ label, values: cpu, color: color(1) }],
					format: percent,
					floor: 100
				}
			},
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: orNone(use?.memory, bytes),
				detail: use && total ? `${percent((use.memory / total) * 100)} of the machine` : undefined,
				chart: {
					series: [{ label, values: at((u) => u.memory), color: color(2) }],
					format: bytes,
					floor: total
				}
			},
			{
				icon: DiskIoIcon,
				label: 'Disk',
				value: orNone(flow(use?.disk), rate),
				detail: use?.disk && `Read ${rate(use.disk.in)} · Write ${rate(use.disk.out)}`,
				chart: {
					series: [{ label, values: at((u) => flow(u.disk)), color: color(3) }],
					format: rate
				}
			},
			{
				icon: NetIcon,
				label: 'Network',
				value: orNone(flow(use?.net), rate),
				detail: use?.net && `↓ ${rate(use.net.in)} · ↑ ${rate(use.net.out)}`,
				chart: {
					series: [
						{ label: 'Received', values: at((u) => u.net?.in), color: color(1) },
						{ label: 'Sent', values: at((u) => u.net?.out), color: color(3) }
					],
					format: rate
				}
			}
		];
	});
</script>

<svelte:head><title>{unit ? displayName(unit) : page.params.name} · {meta.name}</title></svelte:head
>

<main>
	{#if unit}
		<InfoCard title={displayName(unit)} {facts}>
			{#snippet after()}<Unmanaged name={unit.name} />{/snippet}
			{#snippet lead()}<UnitDot {unit} size="0.625rem" />{/snippet}
			{#snippet end()}<UnitActions {unit} />{/snippet}
		</InfoCard>
		{#if stats.length}<UsageCard label="Usage" {stats} {times} />{/if}
		{#key unit.name}<LogView unit={unit.name} />{/key}
	{:else}
		<Card class="missing">
			{#if live.ready}
				<p>No container named “{page.params.name}”.</p>
			{:else}
				<span class="loading"><Spinner /></span>
			{/if}
		</Card>
	{/if}
</main>

<style>
	main {
		display: grid;
		gap: 1rem;
		margin-bottom: 3.5rem;
	}

	main :global(.missing) {
		display: grid;
		place-items: center;
		height: 9.25rem;
		color: var(--color-muted);
		font-size: 0.875rem;
	}

	.loading {
		display: inline-flex;
		font-size: 2.5rem;
		opacity: 0.6;
	}
</style>
