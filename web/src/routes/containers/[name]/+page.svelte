<script lang="ts">
	import { page } from '$app/state';
	import { flow, sumUsage, type Unit, type Usage } from '#lib/api.ts';
	import Card from '#lib/components/Card.svelte';
	import FileDot from '#lib/components/FileDot.svelte';
	import GroupMark from '#lib/components/GroupMark.svelte';
	import InfoCard, { type Fact } from '#lib/components/InfoCard.svelte';
	import Links from '#lib/components/Links.svelte';
	import Ports from '#lib/components/Ports.svelte';
	import UpdateMark from '#lib/components/UpdateMark.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import UnitActions from '#lib/components/UnitActions.svelte';
	import UnitDot from '#lib/components/UnitDot.svelte';
	import Unmanaged from '#lib/components/Unmanaged.svelte';
	import { files } from '#lib/files.svelte.ts';
	import UsageCard, { type Stat } from '#lib/components/UsageCard.svelte';
	import { bytes, duration, none, orNone, percent, rate } from '#lib/format.ts';
	import {
		CpuIcon,
		DiskIoIcon,
		MemoryIcon,
		NetIcon,
		NetworksIcon,
		PortsIcon,
		UptimeIcon
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { since } from '#lib/now.svelte.ts';
	import { shownPorts } from '#lib/ports.ts';
	import { enginesNotice, healthNotices } from '#lib/reasons.ts';
	import { displayName, groupActive, groupName, groupPath, unitAt } from '#lib/units.ts';
	import LogView from './LogView.svelte';

	files.load();

	/** The page's group, when its name is not a container's: its file, and its target as a unit. */
	const group = $derived.by(() => {
		const name = page.params.name ?? '';
		if (unitAt(name, live.units.values())) return undefined;
		const file = files.groups.find(
			(f) =>
				groupPath(`${f.group}.target`, live.units.values()) ===
				`/containers/${encodeURIComponent(name)}`
		);
		if (!file) return undefined;
		const members = [...live.units.values()].filter((u) => file.units.includes(u.name));
		const unit: Unit = {
			name: `${file.group}.target`,
			description: '',
			load: 'loaded',
			active: groupActive(members),
			sub: ''
		};
		return { file, unit, members };
	});
	const unit = $derived(group?.unit ?? unitAt(page.params.name ?? '', live.units.values()));
	const title = $derived(unit && (group ? groupName(unit.name) : displayName(unit)));
	/** The containers' services the page is about: the group's, or its own. */
	const names = $derived(group ? group.members.map((m) => m.name) : unit ? [unit.name] : []);
	const color = (n: number) => `var(--color-chart-${n})`;
	const times = $derived(live.history.map((p) => p.t));

	/** Its ports and networks, when it has any, and how long it has run: a group's, since the
	 *  last of its containers started. */
	const facts = $derived.by((): Fact[] => {
		const stats = live.stats;
		const ports = shownPorts(
			names.map((n) => stats?.ports?.[n]),
			location.hostname
		);
		const networks = [...new Set(names.flatMap((n) => stats?.networks?.[n] ?? []))].sort();
		const started = names
			.map((n) => stats?.started?.[n])
			.filter((t) => t !== undefined)
			.sort()
			.at(-1);
		return [
			...(ports.length
				? [
						{
							icon: PortsIcon,
							value: ports.map((p) => p.label).join(', '),
							label: 'Ports',
							body: portsFact
						}
					]
				: []),
			...(networks.length
				? [{ icon: NetworksIcon, value: networks.join(', '), label: 'Networks' }]
				: []),
			{ icon: UptimeIcon, value: started ? duration(since(started)) : none, label: 'Uptime' }
		];
	});

	/** The page's numbers in a reading: the container's, or the group's containers' together. */
	const usageIn = (units: Record<string, Usage> | undefined): Usage | undefined =>
		group ? sumUsage(group.members.map((m) => units?.[m.name])) : unit && units?.[unit.name];

	const stats = $derived.by((): Stat[] => {
		if (!unit) return [];
		const label = title ?? '';
		const use = usageIn(live.stats?.units);
		const total = live.stats?.system.memoryTotal;
		const h = live.history;
		const at = (get: (u: Usage) => number | undefined) =>
			h.map((p) => {
				const u = usageIn(p.units);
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

{#snippet portsFact()}<Ports units={names} text />{/snippet}

<svelte:head><title>{title ?? page.params.name} · {meta.name}</title></svelte:head>

<main class="page">
	{#if unit}
		<InfoCard
			title={title ?? ''}
			{facts}
			notices={[
				enginesNotice(live.stats?.engines, names),
				...healthNotices(live.stats?.health, names)
			]}
		>
			{#snippet after()}{#if group}<GroupMark file={group.file} />{:else}<Unmanaged
						name={unit.name}
					/>{/if}<Links units={names} group={group?.unit.name} /><UpdateMark
					units={names}
					name={title ?? ''}
				/>{/snippet}
			{#snippet lead()}{#if group}<FileDot file={group.file} count={false} />{:else}<UnitDot
						{unit}
					/>{/if}{/snippet}
			{#snippet end()}<UnitActions {unit} fold />{/snippet}
		</InfoCard>
		{#if stats.length}<UsageCard label="Usage" {stats} {times} />{/if}
		{#key unit.name}<LogView unit={unit.name} />{/key}
	{:else}
		<Card class="empty-state">
			{#if live.ready}
				<p>No container named “{page.params.name}”.</p>
			{:else}
				<Spinner placeholder />
			{/if}
		</Card>
	{/if}
</main>
