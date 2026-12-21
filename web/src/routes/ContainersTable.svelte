<script lang="ts">
	import { goto } from '$app/navigation';
	import { flow, sumUsage, type FolderFile, type Unit, type Usage } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import Caret from '#lib/components/Caret.svelte';
	import Filter from '#lib/components/Filter.svelte';
	import Meter from '#lib/components/Meter.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import StatePill from '#lib/components/StatePill.svelte';
	import FileDot from '#lib/components/FileDot.svelte';
	import GroupMark from '#lib/components/GroupMark.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import UnitActions from '#lib/components/UnitActions.svelte';
	import UnitDot from '#lib/components/UnitDot.svelte';
	import { bytes, none, percent, rate } from '#lib/format.ts';
	import {
		ContainerIcon,
		CpuIcon,
		DiskIoIcon,
		EditIcon,
		MemoryIcon,
		NameIcon,
		NetIcon,
		SortIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { enginesOf } from '#lib/reasons.ts';
	import Unmanaged from '#lib/components/Unmanaged.svelte';
	import UpdateMark from '#lib/components/UpdateMark.svelte';
	import CheckUpdates from './CheckUpdates.svelte';
	import Prune from './Prune.svelte';
	import { files, fileTitle, stackPath } from '#lib/files.svelte.ts';
	import { SvelteSet } from 'svelte/reactivity';
	import {
		detailPath,
		displayName,
		groupActive,
		groupName,
		groupPath,
		ownDescription,
		tally,
		unitState
	} from '#lib/units.ts';

	type Key = 'name' | 'cpu' | 'memory' | 'disk' | 'net';
	const columns: { key: Key; name: string; icon: IconComponent }[] = [
		{ key: 'name', name: 'Name', icon: NameIcon },
		{ key: 'cpu', name: 'CPU', icon: CpuIcon },
		{ key: 'memory', name: 'Memory', icon: MemoryIcon },
		{ key: 'disk', name: 'Disk', icon: DiskIoIcon },
		{ key: 'net', name: 'Net', icon: NetIcon }
	];

	let filter = $state('');

	// While filtering, the table keeps the height it had before, so the page does not shrink under
	// the field being typed in.
	let height = $state(0);
	let unfiltered = $state(0);
	$effect(() => {
		if (!filter) unfiltered = height;
	});

	/** A click on a row, not on its buttons or menu, not ending a selection and not used (a tooltip's tap), opens it. */
	function open(e: MouseEvent, href: string) {
		const target = e.target as HTMLElement;
		if (
			e.defaultPrevented ||
			target.closest('button, a, [popover], .actions-cell') ||
			getSelection()?.toString()
		)
			return;
		goto(href);
	}

	files.load();

	/**
	 * A container, a group (a file of the folder whose target runs its containers: one row, with
	 * theirs under it when opened), or a file Disabled, whose containers the system does not have.
	 */
	type Row =
		| { kind: 'unit'; unit: Unit; member?: boolean }
		| { kind: 'group'; file: FolderFile; unit: Unit; members: Unit[] }
		| { kind: 'off'; file: FolderFile };
	const rowName = (r: Row) =>
		r.kind === 'unit'
			? displayName(r.unit)
			: r.kind === 'group'
				? groupName(r.unit.name)
				: fileTitle(r.file.name);
	const rowKey = (r: Row) => (r.kind === 'off' ? `file:${r.file.name}` : r.unit.name);
	// Undefined: the default, by name, with no header marked.
	let sort = $state<{ key: Key; desc: boolean }>();

	/** The groups opened, by target. */
	const opened = new SvelteSet<string>();
	function toggle(target: string) {
		if (opened.has(target)) opened.delete(target);
		else opened.add(target);
	}

	const usage = (u: Unit): Usage | undefined => live.stats?.units[u.name];
	/** Why the numbers of these containers are not known, when not: their engine does not answer,
	 *  or, for one running, neither engine knows it. */
	function unknownWhy(units: Unit[]): 'engine' | 'unknown' | undefined {
		const names = units.map((u) => u.name);
		if (names.length && enginesOf(live.stats?.engines, names).length) return 'engine';
		return units.length === 1 ? live.stats?.unmeasured?.[names[0]] : undefined;
	}
	const rowUsage = (r: Row): Usage | undefined =>
		r.kind === 'unit'
			? usage(r.unit)
			: r.kind === 'group'
				? sumUsage(r.members.map(usage))
				: undefined;
	const longest = (labels: string[]) => labels.reduce((a, b) => (b.length > a.length ? b : a), '');
	const sortValue: Record<Exclude<Key, 'name'>, (u: Usage | undefined) => number | undefined> = {
		cpu: (u) => u?.cpu,
		memory: (u) => u?.memory,
		disk: (u) => flow(u?.disk),
		net: (u) => flow(u?.net)
	};

	function sorted(list: Row[]): Row[] {
		const { key, desc } = sort ?? { key: 'name', desc: false };
		const sign = desc ? -1 : 1;
		// By the name shown: the full one would put docker.service after docker-caddy.service.
		if (key === 'name') {
			return list.sort((a, b) => {
				const [x, y] = [rowName(a), rowName(b)];
				return sign * (x < y ? -1 : x > y ? 1 : 0);
			});
		}
		// Rows without a number go last either way.
		return list.sort((a, b) => {
			const x = sortValue[key](rowUsage(a));
			const y = sortValue[key](rowUsage(b));
			if (x === undefined || y === undefined) return x === y ? 0 : x === undefined ? 1 : -1;
			return sign * (x - y);
		});
	}

	const rows = $derived.by((): Row[] => {
		const needle = filter.trim().toLowerCase();
		const matches = (u: Unit) =>
			!needle ||
			u.name.toLowerCase().includes(needle) ||
			(ownDescription(u)?.toLowerCase().includes(needle) ?? false);
		const all = [...live.units.values()];
		const grouped = new Set(files.groups.flatMap((f) => f.units));
		const groups = files.groups
			.map((file): Row & { kind: 'group' } => {
				const members = all.filter((u) => file.units.includes(u.name));
				const target = `${file.group}.target`;
				const unit = {
					name: target,
					description: '',
					load: 'loaded',
					active: groupActive(members),
					sub: ''
				};
				return { kind: 'group', file, unit, members };
			})
			.filter((g) => g.members.length);
		// A group the filter names shows all its containers; one it does not, those it names.
		const shown = (g: Row & { kind: 'group' }) =>
			!needle || groupName(g.unit.name).toLowerCase().includes(needle) || matches(g.unit)
				? g.members
				: g.members.filter(matches);
		const top: Row[] = [
			...all
				.filter((u) => !grouped.has(u.name) && matches(u))
				.map((unit) => ({ kind: 'unit' as const, unit })),
			...groups.filter((g) => shown(g).length),
			...files.disabled
				.filter((f) => !needle || f.name.toLowerCase().includes(needle))
				.map((file) => ({ kind: 'off' as const, file }))
		];
		return sorted(top).flatMap((r) => {
			if (r.kind !== 'group') return [r];
			const members = shown(r);
			const open = opened.has(r.unit.name) || (needle && members.length < r.members.length);
			if (!open) return [r];
			return [r, ...sorted(members.map((unit) => ({ kind: 'unit' as const, unit, member: true })))];
		});
	});

	const widest = $derived.by(() => {
		const used = rows.map(rowUsage).filter((u) => u !== undefined);
		return {
			cpu: longest(used.map((u) => percent(u.cpu))),
			memory: longest(used.map((u) => bytes(u.memory)))
		};
	});

	const rowHeight = $derived(live.units.size > 10 ? 56 : 60);
	const running = $derived([...live.units.values()].filter((u) => u.active === 'active').length);
	/** The table's rows, the filter aside: the containers, and the files Disabled. */
	const total = $derived(live.units.size + files.disabled.length);
	const why = {
		engine: 'No usage: Docker or Podman did not answer',
		unknown: 'No usage: Docker and Podman do not know this container'
	};
	const memoryTotal = $derived(live.stats?.system.memoryTotal ?? 0);

	function toggleSort(key: Key) {
		sort = { key, desc: sort?.key === key && !sort.desc };
	}
</script>

{#snippet noRows()}
	{#if !live.ready}<Spinner placeholder />{:else if files.folder && !filter.trim()}No containers
		yet: <a href={stackPath()}>create one in the Stack Editor</a>.{:else}No containers found.{/if}
{/snippet}

<!-- A number a row has not got: why, when unknown; an empty bar where the column has bars, when
     it is 0 (not running). -->
{#snippet missing(reason: 'engine' | 'unknown' | undefined, widest?: string)}
	{#if reason}
		<Tooltip text={why[reason]}><span class="missing">{none}</span></Tooltip>
	{:else if widest !== undefined}
		<Meter value={0} label={none} {widest} idle />
	{:else}
		<span class="missing">{none}</span>
	{/if}
{/snippet}

<!-- The numbers' cells, of a row's containers: none at all when their engine does not answer,
     running or not; and no empty bars in any row while an engine does not answer. -->
{#snippet numbers(given: Usage | undefined, units: Unit[] = [])}
	{@const reason = unknownWhy(units)}
	{@const use = reason === 'engine' ? undefined : given}
	{@const bars = !live.stats?.engines?.length}
	<td class="col-cpu"
		>{#if use}<Meter value={use.cpu} widest={widest.cpu} />{:else}{@render missing(
				reason,
				bars ? widest.cpu : undefined
			)}{/if}</td
	>
	<td class="col-memory">
		{#if use}
			<Meter
				value={memoryTotal ? (use.memory / memoryTotal) * 100 : 0}
				label={bytes(use.memory)}
				widest={widest.memory}
			/>
		{:else}
			{@render missing(reason, bars ? widest.memory : undefined)}
		{/if}
	</td>
	<td class="col-disk">
		{#if use?.disk}
			<Tooltip text="Read {rate(use.disk.in)} · Write {rate(use.disk.out)}">
				<span>{rate(use.disk.in + use.disk.out)}</span>
			</Tooltip>
		{:else}
			{@render missing(reason)}
		{/if}
	</td>
	<td class="col-net">
		{#if use?.net}
			<Tooltip text="Received {rate(use.net.in)} · Sent {rate(use.net.out)}">
				<span>{rate(use.net.in + use.net.out)}</span>
			</Tooltip>
		{:else}
			{@render missing(reason)}
		{/if}
	</td>
{/snippet}

<Card class="containers">
	<CardHead title="Containers">
		{#if total}
			<Tooltip text={tally([...live.units.values()], files.disabled.length, live.stats?.health)}>
				<span class="running"><ContainerIcon />{running} / {total}</span>
			</Tooltip>
		{/if}
		{#snippet tools()}
			<CheckUpdates />
			<Prune />
			<Filter bind:value={filter} />
		{/snippet}
	</CardHead>

	<div class="held" bind:clientHeight={height} style:min-height={filter ? `${unfiltered}px` : null}>
		<Table class="containers-table" empty={rows.length ? undefined : noRows}>
			<thead>
				<tr>
					{#each columns as column (column.key)}
						<th class="col-{column.key}">
							<Button
								variant="ghost"
								class="sort {sort?.key === column.key ? 'sorted' : ''}"
								onclick={() => toggleSort(column.key)}
							>
								<column.icon />{column.name}<SortIcon />
							</Button>
						</th>
					{/each}
					<th class="col-actions"><span class="sr-only">Actions</span></th>
				</tr>
			</thead>
			<tbody>
				{#each rows as row (rowKey(row))}
					{#if row.kind === 'off'}
						{@const href = stackPath(row.file.name)}
						<tr class="idle" style:--row-height="{rowHeight}px" onclick={(e) => open(e, href)}>
							<td class="col-name">
								<span class="name">
									<FileDot file={row.file} />
									<a class="text ellipsis" {href}>{fileTitle(row.file.name)}</a>
									<StatePill state="disabled" />
								</span>
							</td>
							{@render numbers(undefined)}
							<td class="col-actions actions-cell">
								<span class="off-actions">
									<Tooltip text="Edit">
										<Button {href} variant="ghost" size="small-square" aria-label="Edit"
											><EditIcon /></Button
										>
									</Tooltip>
								</span>
							</td>
						</tr>
					{:else if row.kind === 'group'}
						{@const href = groupPath(row.unit.name, live.units.values())}
						{@const name = groupName(row.unit.name)}
						{@const isOpen = opened.has(row.unit.name)}
						<tr
							class:idle={!row.members.some((u) => u.active === 'active')}
							style:--row-height="{rowHeight}px"
							onclick={(e) => open(e, href)}
						>
							<td class="col-name">
								<span class="name">
									<FileDot file={row.file} count={false} />
									<a class="text ellipsis" {href}>{name}</a>
									<GroupMark file={row.file} />
									<UpdateMark units={row.file.units} {name} />
									<Tooltip text={isOpen ? 'Hide its containers' : 'Show its containers'}>
										<Button
											variant="ghost"
											size="small-square"
											class="toggle"
											aria-label={isOpen
												? `Hide ${name}’s containers`
												: `Show ${name}’s containers`}
											aria-expanded={isOpen}
											onclick={() => toggle(row.unit.name)}><Caret /></Button
										>
									</Tooltip>
									<StatePill state={row.file.state} />
								</span>
							</td>
							{@render numbers(rowUsage(row), row.members)}
							<td class="col-actions actions-cell"><UnitActions unit={row.unit} fold /></td>
						</tr>
					{:else}
						{@const unit = row.unit}
						{@const state = unitState(unit)}
						{@const href = detailPath(unit, live.units.values())}
						<tr
							class:idle={state === 'idle'}
							class:member={row.member}
							style:--row-height="{rowHeight}px"
							onclick={(e) => open(e, href)}
						>
							<td class="col-name">
								<span class="name">
									{#if row.member}<span class="branch" aria-hidden="true">⤷</span>{/if}
									<UnitDot {unit} />
									<Tooltip
										text={ownDescription(unit)}
										whole={[displayName(unit), ownDescription(unit)].filter(Boolean).join(': ')}
									>
										<a class="text ellipsis" {href}>{displayName(unit)}</a>
									</Tooltip>
									{#if !row.member}
										<StatePill state={files.fileOf(unit.name)?.state} />
										<Unmanaged name={unit.name} />
									{/if}
									<UpdateMark units={[unit.name]} name={displayName(unit)} />
								</span>
							</td>
							{@render numbers(usage(unit), [unit])}
							<td class="col-actions actions-cell"><UnitActions {unit} fold /></td>
						</tr>
					{/if}
				{/each}
			</tbody>
		</Table>
	</div>
</Card>

<style>
	:global(.containers) {
		container: containers / inline-size;
	}

	.running {
		display: inline-flex;
		align-items: center;
		height: var(--control-height);
		gap: var(--space-1-5);
		color: var(--color-muted);
		font-size: var(--text-sm);
		font-weight: 500;

		:global(.icon) {
			font-size: var(--icon-size);
		}
	}

	.missing {
		color: var(--color-muted);
	}

	/* As the card narrows, the name keeps --name-min: first the meters give up their width, down
	   to the number alone, then the columns go, the least telling first; then the actions fold
	   into their menu and the name takes what is left. Each step is where the name would go
	   below its least. */
	:global(.containers-table) {
		--name-min: 12rem;
		--meter: 15rem;
		--meter-min: 10rem;
		--rate: 8.5rem;
		--actions: 12.5rem;

		table-layout: fixed;
	}

	.col-cpu,
	.col-memory {
		width: clamp(
			var(--meter-min),
			(100cqi - var(--name-min) - 2 * var(--rate) - var(--actions)) / 2,
			var(--meter)
		);
	}

	.col-disk,
	.col-net {
		width: var(--rate);
	}

	.col-actions {
		width: var(--actions);
	}

	/* name-min + 2 meter-min + 2 rate + actions */
	@container containers (width < 61.5rem) {
		.col-disk {
			display: none;
		}
	}

	/* name-min + 2 meter-min + rate + actions */
	@container containers (width < 53rem) {
		.col-net {
			display: none;
		}
	}

	/* name-min + 2 meter-min + actions */
	@container containers (width < 44.5rem) {
		.col-memory {
			display: none;
		}
	}

	/* name-min + meter-min + actions */
	@container containers (width < 34.5rem) {
		.col-cpu {
			display: none;
		}
	}

	/* name-min + actions: the menu alone is left, as wide as its button and the cell's padding. */
	@container containers (width < 24.5rem) {
		.col-actions {
			width: 4rem;
		}
	}

	thead {
		position: sticky;
		top: 0;
		z-index: 1;
	}

	th {
		/* The sort button's own 0.75rem makes the header text start where the cells' does. */
		padding: 0 var(--space-1-5) 0 var(--space-5);

		&:first-child {
			padding-inline-start: var(--space-1-5);
		}
	}

	th :global(.sort) {
		height: var(--space-9);
		padding: 0 var(--space-3);
		gap: 0;
		transition-duration: var(--duration-fast);

		:global(.icon) {
			font-size: var(--icon-size);
		}
		:global(.icon:first-child) {
			margin-inline-end: var(--space-2);
		}
		:global(.icon:last-child) {
			margin-inline-start: var(--space-2);
		}
	}

	th :global(.sorted) {
		background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		color: var(--color-text);
	}

	tbody tr {
		height: var(--row-height);
		cursor: pointer;
		transition: opacity var(--duration-default);

		&.idle {
			opacity: 0.5;
		}
	}

	td {
		padding: 0 0 0 var(--space-8);

		&:first-child {
			/* Under the header's text, after the sort button's padding. */
			padding-inline-start: calc(var(--space-1-5) + var(--space-3));
		}
	}

	.name {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-weight: 500;
		white-space: nowrap;
	}

	.text {
		color: inherit;
		text-decoration: none;
	}

	/* Where a dot is in the other rows: a group's containers' dots come after it. */
	.branch {
		color: var(--color-muted);
		line-height: 1;
	}

	/* As tall as the name, so the row keeps its height. */
	.name :global(.toggle) {
		color: var(--color-muted);
	}

	/* A group's containers, under it: on the page's background, so they read as inside it. */
	tbody tr.member {
		background: var(--color-bg);

		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-muted-bg) 20%, var(--color-bg));
			}
		}
	}

	.actions-cell {
		padding-inline: var(--space-4) var(--space-3);
		cursor: default;
	}

	/* Where the menu's button sits in the other rows. */
	.off-actions {
		display: flex;
		justify-content: end;
	}
</style>
