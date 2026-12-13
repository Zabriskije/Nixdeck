<script lang="ts">
	import { page } from '$app/state';
	import { flow, type Usage } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import InfoCard from '#lib/components/InfoCard.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import StatusDot from '#lib/components/StatusDot.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import UnitActions from '#lib/components/UnitActions.svelte';
	import UsageCard, { type Stat } from '#lib/components/UsageCard.svelte';
	import { bytes, orNone, percent, rate } from '#lib/format.ts';
	import { BackIcon, ContainerIcon, CpuIcon, DiskIoIcon, MemoryIcon, NetIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { displayName, stateName, unitAt, unitState } from '#lib/units.ts';
	import LogView from './LogView.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});

	const unit = $derived(unitAt(page.params.name ?? '', live.units.values()));
	const color = (n: number) => `var(--color-chart-${n})`;
	const times = $derived(live.history.map((p) => p.t));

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
		return [
			{
				icon: CpuIcon,
				label: 'CPU',
				value: orNone(use?.cpu, percent),
				chart: {
					series: [{ label, values: at((u) => u.cpu), color: color(1) }],
					format: percent,
					floor: 10
				}
			},
			{
				icon: MemoryIcon,
				label: 'Memory',
				value: orNone(use?.memory, bytes),
				detail: use && total ? `${percent((use.memory / total) * 100)} of the machine` : undefined,
				chart: { series: [{ label, values: at((u) => u.memory), color: color(2) }], format: bytes }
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
	<div><Button variant="ghost" href="/" class="back"><BackIcon />All containers</Button></div>
	{#if unit}
		<InfoCard
			title={displayName(unit)}
			facts={[{ icon: ContainerIcon, value: unit.name, label: unit.description || 'Service' }]}
		>
			{#snippet lead()}
				<Tooltip text={stateName(unit)}>
					<span class="dot"><StatusDot state={unitState(unit)} size="0.625rem" /></span>
				</Tooltip>
			{/snippet}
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

	main :global(.back) {
		margin-inline-start: -0.75rem;
		color: var(--color-muted);
	}

	.dot {
		display: inline-flex;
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
