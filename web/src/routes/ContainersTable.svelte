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
	import Links from '#lib/components/Links.svelte';
	import Ports from '#lib/components/Ports.svelte';
	import StateMark from '#lib/components/StateMark.svelte';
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
	import { shown as after } from '#lib/shown.svelte.ts';
	import { files, fileTitle, stacksPath } from '#lib/files.svelte.ts';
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

	const running = $derived([...live.units.values()].filter((u) => u.active === 'active').length);
	/** The table's rows, the filter aside: the containers, and the files Disabled. */
	const total = $derived(live.units.size + files.disabled.length);
	const why = {
		engine: 'No usage: Docker or Podman did not answer',
		unknown: 'No usage: Docker and Podman cannot find this container'
	};
	const memoryTotal = $derived(live.stats?.system.memoryTotal ?? 0);

	let held = $state<HTMLElement>();
	/** The name column's whole width, and the frame's sides, measured. */
	let nameWidth = 0;

	/** Each step on top of those before it: the bars go, CPU and Memory as wide as their header;
	 *  then the columns, the least telling first; then the actions fold into their menu. */
	const steps = ['figures', 'disk', 'net', 'memory', 'cpu', 'actions'];

	/** Each column as wide as what it holds, unclipped: the name's, and CPU's and Memory's without
	 *  their bars. */
	function measure() {
		if (!held) return;
		const table = held.querySelector('table')!;
		loosen();
		held.dataset.fit = '';
		held.dataset.measure = '';
		const width = (e: Element) => e.getBoundingClientRect().width;
		const head = (col: string) => width(table.querySelector(`th.col-${col}`)!);
		const figure = (col: string) => {
			const cells = [...table.querySelectorAll(`td.col-${col}`)];
			const start = cells.length ? parseFloat(getComputedStyle(cells[0]).paddingInlineStart) : 0;
			const labels = cells.flatMap((c) => [...c.querySelectorAll('.label')].map(width));
			return Math.max(head(col), ...labels.map((w) => w + start));
		};
		const frame = getComputedStyle(table.parentElement!);
		const sides = parseFloat(frame.borderLeftWidth) + parseFloat(frame.borderRightWidth);
		// Whole pixels, as the columns are laid out: a fraction short, the name would be cut.
		nameWidth = Math.ceil(head('name'));
		held.style.setProperty('--name', `${nameWidth + sides}px`);
		held.style.setProperty('--cpu-figure', `${figure('cpu')}px`);
		held.style.setProperty('--memory-figure', `${figure('memory')}px`);
		delete held.dataset.measure;
		fit();
	}

	/** Puts back what follows the names, and returns their rows' names. */
	function loosen() {
		const names = [...held!.querySelectorAll<HTMLElement>('td.col-name .name')];
		for (const n of names) delete n.dataset.tight;
		return names;
	}

	function isCut(name: HTMLElement) {
		const text = name.querySelector('.ellipsis')!;
		const all = document.createRange();
		all.selectNodeContents(text);
		return all.getBoundingClientRect().width > text.getBoundingClientRect().width + 0.01;
	}

	/** As the card narrows, the name stays whole while anything else can give way: the first step
	 *  that leaves it its width. Past them all, in each row whose name is cut, the links become an
	 *  icon, then the ports go. */
	function fit() {
		if (!held || !nameWidth) return;
		const name = held.querySelector('th.col-name')!;
		const frame = name.closest('table')!.parentElement!;
		const names = loosen();
		for (let n = 0; n <= steps.length; n++) {
			held.dataset.fit = steps.slice(0, n).join(' ');
			const whole = name.getBoundingClientRect().width >= nameWidth - 0.01;
			if (whole && frame.scrollWidth <= frame.clientWidth) return;
		}
		let cut = names;
		for (const step of ['links', 'ports']) {
			cut = cut.filter(isCut);
			for (const n of cut) n.dataset.tight = step;
		}
	}

	$effect(() => {
		if (!held) return;
		const table = held.querySelector('table')!;
		let frame = 0;
		const later = () => {
			cancelAnimationFrame(frame);
			frame = requestAnimationFrame(measure);
		};
		measure();
		const changed = new MutationObserver(later);
		changed.observe(table, { childList: true, subtree: true, characterData: true });
		const resized = new ResizeObserver(fit);
		resized.observe(held);
		document.fonts.ready.then(measure);
		return () => {
			cancelAnimationFrame(frame);
			changed.disconnect();
			resized.disconnect();
		};
	});

	function toggleSort(key: Key) {
		sort = { key, desc: sort?.key === key && !sort.desc };
	}
</script>

{#snippet noRows()}
	{#if !live.ready}<Spinner placeholder />{:else if files.folder && !filter.trim()}No containers
		yet: <a href={stacksPath()}>create one in the stack editor</a>.{:else}No containers found.{/if}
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
	{const reason = $derived(unknownWhy(units))}
	{const use = $derived(reason === 'engine' ? undefined : given)}
	{const bars = $derived(!live.stats?.engines?.length)}
	<td class="col-cpu">
		{#if use}<Meter value={use.cpu} widest={widest.cpu} />{:else}{@render missing(
				reason,
				bars ? widest.cpu : undefined
			)}{/if}
	</td>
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

<Card>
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

	<div
		class="held"
		bind:this={held}
		bind:clientHeight={height}
		style:min-height={filter ? `${unfiltered}px` : null}
	>
		<Table
			class="containers-table {live.units.size > 10 ? 'dense' : ''}"
			sortable
			empty={rows.length ? undefined : noRows}
		>
			<thead>
				<tr>
					{#each columns as column (column.key)}
						<th
							class="col-{column.key}"
							aria-sort={sort?.key !== column.key
								? undefined
								: sort.desc
									? 'descending'
									: 'ascending'}
						>
							<Button variant="ghost" size="small" onclick={() => toggleSort(column.key)}>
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
						{const href = $derived(stacksPath(row.file.name))}
						<tr class="idle" onclick={(e) => open(e, href)}>
							<td class="col-name">
								<span class="name">
									<FileDot file={row.file} />
									<a class="text ellipsis" {href}>{fileTitle(row.file.name)}</a>
									<StateMark state="disabled" />
								</span>
							</td>
							{@render numbers(undefined)}
							<td class="col-actions actions-cell">
								<span class="off-actions">
									<Tooltip text="Edit">
										<Button {href} variant="ghost" size="small-square" aria-label="Edit">
											<EditIcon />
										</Button>
									</Tooltip>
								</span>
							</td>
						</tr>
					{:else if row.kind === 'group'}
						{const href = $derived(groupPath(row.unit.name, live.units.values()))}
						{const name = $derived(groupName(row.unit.name))}
						{const isOpen = $derived(opened.has(row.unit.name))}
						<tr
							class={{ idle: !row.members.some((u) => u.active === 'active') }}
							onclick={(e) => open(e, href)}
						>
							<td class="col-name">
								<span class="name">
									<FileDot file={row.file} count={false} />
									<a class="text ellipsis" {href}>{name}</a>
									<GroupMark file={row.file} />
									<StateMark state={row.file.state} />
									{#if after.state.showPorts}<Ports units={row.file.units} />{/if}
									<Links units={row.file.units} group={row.unit.name} />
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
											onclick={() => toggle(row.unit.name)}
										>
											<Caret />
										</Button>
									</Tooltip>
								</span>
							</td>
							{@render numbers(rowUsage(row), row.members)}
							<td class="col-actions actions-cell"><UnitActions unit={row.unit} fold /></td>
						</tr>
					{:else}
						{const unit = $derived(row.unit)}
						{const state = $derived(unitState(unit))}
						{const href = $derived(detailPath(unit, live.units.values()))}
						<tr
							class={{ idle: state === 'idle', member: row.member }}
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
										<StateMark state={files.fileOf(unit.name)?.state} />
										<Unmanaged name={unit.name} />
									{/if}
									{#if after.state.showPorts}<Ports units={[unit.name]} />{/if}
									<Links units={[unit.name]} />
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
	/* The table's room, for its columns' widths. */
	.held {
		container: containers / inline-size;
		/* The name's whole width with the frame's sides, set by measure(). */
		--name: 0rem;
	}

	/* As tall as its icon: beside the title, the title's letters set the line. */
	.running {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1-5);
		color: var(--color-muted);
		font-size: var(--text-sm);
		line-height: 1;
		font-weight: 500;

		:global(.icon) {
			font-size: var(--icon-size);
		}
	}

	.missing {
		color: var(--color-muted);
	}

	/* Wide, the meters take what the name leaves, between their least with a bar and --meter; the
	   steps past that are fit()'s, each as data-fit on .held. */
	:global(.containers-table) {
		--meter: 15rem;
		/* A touch over where a meter's bar goes, so rounding never hides it. */
		--meter-min: calc(8.5rem + var(--cell-start) + var(--space-0-5));
		--rate: 8.5rem;
		--actions: 12.5rem;
		/* Its columns apart by their start alone, the first a touch in from the edge. */
		--cell-start: var(--space-8);
		--cell-end: 0;
		--cell-edge: calc(var(--space-1-5) + var(--space-3));
		/* Taller while there are few. */
		--row-height: calc(var(--control-height-sm) + 2 * var(--space-3));

		table-layout: fixed;

		&.dense {
			--row-height: calc(var(--control-height-sm) + 2 * var(--space-2-5));
		}
	}

	.col-cpu,
	.col-memory {
		width: clamp(
			var(--meter-min),
			(100cqi - var(--name) - 2 * var(--rate) - var(--actions)) / 2,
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

	/* Measured: every column as wide as what it holds. */
	.held:global([data-measure]) :global(table) {
		table-layout: auto;
		width: max-content;
	}

	.held:global([data-measure]) :global(:is(th, td)) {
		width: auto;
	}

	.held:global([data-fit~='figures']) {
		.col-cpu {
			width: var(--cpu-figure);
		}

		.col-memory {
			width: var(--memory-figure);
		}
	}

	.held:global([data-fit~='disk']) .col-disk,
	.held:global([data-fit~='net']) .col-net,
	.held:global([data-fit~='memory']) .col-memory,
	.held:global([data-fit~='cpu']) .col-cpu {
		display: none;
	}

	/* The menu alone, as wide as its button and the cell's padding. */
	.held:global([data-fit~='actions']) .col-actions {
		width: var(--space-16);
	}

	thead {
		position: sticky;
		top: 0;
		z-index: 1;
	}

	tbody tr {
		cursor: pointer;
		transition: opacity var(--duration-default);

		&.idle {
			opacity: var(--opacity-dim);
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
