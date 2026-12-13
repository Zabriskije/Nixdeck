<script lang="ts">
	import { act, type Action, type Unit, type Usage } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import Input from '#lib/components/Input.svelte';
	import Menu from '#lib/components/Menu.svelte';
	import MenuItem from '#lib/components/MenuItem.svelte';
	import Meter from '#lib/components/Meter.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import StatusDot from '#lib/components/StatusDot.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { bytes, none, percent, rate } from '#lib/format.ts';
	import {
		AlertsIcon,
		ClearIcon,
		ContainerIcon,
		CopyIcon,
		CpuIcon,
		DeleteIcon,
		DiskIoIcon,
		EditIcon,
		MemoryIcon,
		MenuIcon,
		NetIcon,
		RestartIcon,
		SortIcon,
		StartIcon,
		StopIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { displayName, stateName, unitState } from '#lib/units.ts';
	import { SvelteMap } from 'svelte/reactivity';

	type Key = 'name' | 'cpu' | 'memory' | 'disk' | 'net';
	const columns: { key: Key; name: string; icon: IconComponent }[] = [
		{ key: 'name', name: 'Container', icon: ContainerIcon },
		{ key: 'cpu', name: 'CPU', icon: CpuIcon },
		{ key: 'memory', name: 'Memory', icon: MemoryIcon },
		{ key: 'disk', name: 'Disk', icon: DiskIoIcon },
		{ key: 'net', name: 'Net', icon: NetIcon }
	];

	let filter = $state('');
	let filterField = $state<HTMLInputElement>();
	let filterFocused = $state(false);

	const isMac = navigator.platform.toUpperCase().includes('MAC');

	function editing(target: EventTarget | null) {
		return (
			target instanceof HTMLElement &&
			(target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
		);
	}

	// ⌘K / Ctrl+K anywhere, or / outside a field, goes to the filter.
	function onkeydown(e: KeyboardEvent) {
		const k = e.key.toLowerCase() === 'k' && (isMac ? e.metaKey : e.ctrlKey);
		const slash = e.key === '/' && !e.metaKey && !e.ctrlKey && !e.altKey && !editing(e.target);
		if (k || slash) {
			e.preventDefault();
			filterField?.focus();
		}
	}

	// The action waiting for systemd to take it, and the last one refused, per service.
	const pending = new SvelteMap<string, Action>();
	const refused = new SvelteMap<string, { action: Action; error: string }>();

	async function run(unit: Unit, action: Action) {
		pending.set(unit.name, action);
		refused.delete(unit.name);
		const error = await act(unit.name, action);
		pending.delete(unit.name);
		if (!error) return;
		refused.set(unit.name, { action, error });
		setTimeout(() => {
			if (refused.get(unit.name)?.error === error) refused.delete(unit.name);
		}, 6000);
	}
	// Undefined: the default, by name, with no header marked.
	let sort = $state<{ key: Key; desc: boolean }>();

	const usage = (u: Unit): Usage | undefined => live.stats?.units[u.name];
	const longest = (labels: string[]) => labels.reduce((a, b) => (b.length > a.length ? b : a), '');
	const flow = (io?: { in: number; out: number }) => (io ? io.in + io.out : undefined);
	const sortValue: Record<Exclude<Key, 'name'>, (u: Unit) => number | undefined> = {
		cpu: (u) => usage(u)?.cpu,
		memory: (u) => usage(u)?.memory,
		disk: (u) => flow(usage(u)?.disk),
		net: (u) => flow(usage(u)?.net)
	};

	const rows = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const list = [...live.units.values()].filter(
			(u) =>
				!needle ||
				u.name.toLowerCase().includes(needle) ||
				u.description.toLowerCase().includes(needle)
		);
		const { key, desc } = sort ?? { key: 'name', desc: false };
		const sign = desc ? -1 : 1;
		// By the name shown: the full one would put docker.service after docker-caddy.service.
		if (key === 'name') {
			return list.sort((a, b) => {
				const [x, y] = [displayName(a), displayName(b)];
				return sign * (x < y ? -1 : x > y ? 1 : 0);
			});
		}
		// Containers without a number go last either way.
		return list.sort((a, b) => {
			const x = sortValue[key](a);
			const y = sortValue[key](b);
			if (x === undefined || y === undefined) return x === y ? 0 : x === undefined ? 1 : -1;
			return sign * (x - y);
		});
	});

	const widest = $derived.by(() => {
		const used = rows.map(usage).filter((u) => u !== undefined);
		return {
			cpu: longest(used.map((u) => percent(u.cpu))),
			memory: longest(used.map((u) => bytes(u.memory)))
		};
	});

	const rowHeight = $derived(live.units.size > 10 ? 56 : 60);
	const running = $derived([...live.units.values()].filter((u) => u.active === 'active').length);
	const why = {
		engine: 'No numbers: Docker or Podman did not answer',
		unknown: 'No numbers: Docker and Podman do not know this container'
	};
	const memoryTotal = $derived(live.stats?.system.memoryTotal ?? 0);

	function toggleSort(key: Key) {
		sort = { key, desc: sort?.key === key && !sort.desc };
	}
</script>

<!-- A number a container has not got: why, when it runs; with an empty bar where the column has
     bars, when it does not. -->
{#snippet missing(unit: Unit, widest?: string)}
	{@const reason = live.stats?.unmeasured?.[unit.name]}
	{#if reason}
		<Tooltip text={why[reason]}><span class="missing">{none}</span></Tooltip>
	{:else if widest !== undefined}
		<Meter value={0} label={none} {widest} idle />
	{:else}
		<span class="missing">{none}</span>
	{/if}
{/snippet}

<!-- Without what, a button still to come. -->
{#snippet action(unit: Unit, name: string, Icon: IconComponent, what?: Action)}
	{@const failure = refused.get(unit.name)}
	{@const failed = what && failure?.action === what}
	<Tooltip text={failed ? `${name} failed: ${failure?.error}` : name}>
		<Button
			variant="ghost"
			size="small-square"
			aria-label={name}
			class={failed ? 'failed' : ''}
			disabled={!what || pending.has(unit.name)}
			onclick={() => what && run(unit, what)}
		>
			{#if what && pending.get(unit.name) === what}<Spinner />{:else}<Icon />{/if}
		</Button>
	</Tooltip>
{/snippet}

<svelte:window {onkeydown} />

<Card class="containers">
	<div class="head">
		<div class="title">
			<h2>All Containers</h2>
			<p>Every container on this machine, kept up to date as it changes.</p>
		</div>
		{#if live.units.size}
			<Tooltip
				text={running === live.units.size
					? 'All running'
					: `${running} running, ${live.units.size - running} stopped`}
			>
				<span class="running tabular"><ContainerIcon />{running} / {live.units.size}</span>
			</Tooltip>
		{/if}
		<Input
			class="filter"
			placeholder="Filter..."
			autocomplete="off"
			aria-keyshortcuts={isMac ? 'Meta+K /' : 'Control+K /'}
			bind:value={filter}
			bind:ref={filterField}
			onfocus={() => (filterFocused = true)}
			onblur={() => (filterFocused = false)}
			end={filter ? clear : filterFocused ? undefined : keys}
		/>
		{#snippet clear()}
			<button class="clear" aria-label="Clear" onclick={() => (filter = '')}><ClearIcon /></button>
		{/snippet}
		{#snippet keys()}
			<span class="keys" aria-hidden="true"><kbd>{isMac ? '⌘' : 'Ctrl'}</kbd><kbd>K</kbd></span>
		{/snippet}
	</div>

	<Table class="containers-table">
		<colgroup>
			<col />
			<col class="meter" />
			<col class="meter" />
			<col class="rate" />
			<col class="rate" />
			<col class="actions-col" />
		</colgroup>
		<thead>
			<tr>
				{#each columns as column (column.key)}
					<th>
						<Button
							variant="ghost"
							class="sort {sort?.key === column.key ? 'sorted' : ''}"
							onclick={() => toggleSort(column.key)}
						>
							<column.icon />{column.name}<SortIcon />
						</Button>
					</th>
				{/each}
				<th><span class="sr-only">Actions</span></th>
			</tr>
		</thead>
		<tbody>
			{#each rows as unit (unit.name)}
				{@const use = usage(unit)}
				{@const state = unitState(unit)}
				<tr class:idle={state === 'idle'} style:height="{rowHeight}px">
					<td>
						<span class="name">
							<Tooltip text={stateName(unit)}>
								<span class="dot"><StatusDot {state} /></span>
							</Tooltip>
							<Tooltip text={unit.description || undefined}>
								<span class="text">{displayName(unit)}</span>
							</Tooltip>
						</span>
					</td>
					<td
						>{#if use}<Meter value={use.cpu} widest={widest.cpu} />{:else}{@render missing(
								unit,
								widest.cpu
							)}{/if}</td
					>
					<td>
						{#if use}
							<Meter
								value={memoryTotal ? (use.memory / memoryTotal) * 100 : 0}
								label={bytes(use.memory)}
								widest={widest.memory}
							/>
						{:else}
							{@render missing(unit, widest.memory)}
						{/if}
					</td>
					<td class="tabular">
						{#if use?.disk}
							<Tooltip text="Read {rate(use.disk.in)} · Write {rate(use.disk.out)}">
								<span>{rate(use.disk.in + use.disk.out)}</span>
							</Tooltip>
						{:else}
							{@render missing(unit)}
						{/if}
					</td>
					<td class="tabular">
						{#if use?.net}
							<Tooltip text="Received {rate(use.net.in)} · Sent {rate(use.net.out)}">
								<span>{rate(use.net.in + use.net.out)}</span>
							</Tooltip>
						{:else}
							{@render missing(unit)}
						{/if}
					</td>
					<td>
						<div class="actions">
							{#if unit.active === 'active' || unit.active === 'activating'}
								{@render action(unit, 'Stop', StopIcon, 'stop')}
							{:else}
								{@render action(unit, 'Start', StartIcon, 'start')}
							{/if}
							{@render action(unit, 'Restart', RestartIcon, 'restart')}
							{@render action(unit, 'Alerts', AlertsIcon)}
							<Menu label="Open menu">
								{#snippet trigger()}<MenuIcon />{/snippet}
								<MenuItem icon={CopyIcon} onclick={() => navigator.clipboard.writeText(unit.name)}>
									Copy name
								</MenuItem>
								<MenuItem icon={EditIcon} disabled>Edit</MenuItem>
								<MenuItem icon={DeleteIcon} disabled>Delete</MenuItem>
							</Menu>
						</div>
					</td>
				</tr>
			{:else}
				<tr>
					<td colspan={columns.length + 1} class="empty">
						{#if live.ready}No containers found.{:else}<span class="loading"><Spinner /></span>{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</Table>
</Card>

<style>
	:global(.containers) {
		padding: 1.5rem;
	}

	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.75rem 1.25rem;
		margin-bottom: 1rem;
	}

	/* Pushes the running count and the filter to the end. */
	.title {
		margin-inline-end: auto;
		padding: 0 0.25rem;
	}

	h2 {
		margin-bottom: 0.5rem;
		font-size: 1.5rem;
		font-weight: 600;
		line-height: 1;
		letter-spacing: -0.025em;
	}

	p {
		color: var(--color-muted);
		font-size: 0.875rem;
	}

	.running {
		display: inline-flex;
		align-items: center;
		height: 2.5rem;
		gap: 0.375rem;
		color: var(--color-muted);
		font-size: 0.875rem;
		font-weight: 500;

		:global(.icon) {
			font-size: 1rem;
		}
	}

	.head :global(.filter) {
		width: 20rem;
	}

	.missing {
		color: var(--color-muted);
	}

	.keys {
		display: flex;
		gap: 0.25rem;
		margin-inline-end: 0.5rem;
		pointer-events: none;
	}

	kbd {
		display: inline-flex;
		align-items: center;
		height: 1.25rem;
		padding: 0 0.375rem;
		border: 1px solid var(--color-border);
		border-radius: 0.25rem;
		background: var(--color-muted-bg);
		color: var(--color-muted);
		font-family: var(--font-mono);
		font-size: 10px;
		font-weight: 500;
	}

	.clear {
		display: grid;
		place-items: center;
		width: 1.75rem;
		height: 1.75rem;
		border: 0;
		border-radius: var(--radius-md);
		background: transparent;
		color: var(--color-muted);
		font-size: 1rem;

		&:hover {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
	}

	:global(.containers-table) {
		min-width: 62rem;
		table-layout: fixed;
	}

	col.meter {
		width: 15rem;
	}

	col.rate {
		width: 8.5rem;
	}

	col.actions-col {
		width: 11.5rem;
	}

	thead {
		position: sticky;
		top: 0;
		z-index: 1;
	}

	th {
		/* The sort button's own 0.75rem makes the header text start where the cells' does. */
		padding: 0 0.375rem 0 1.25rem;

		&:first-child {
			padding-inline-start: 0.375rem;
		}
	}

	th :global(.sort) {
		height: 2.25rem;
		padding: 0 0.75rem;
		gap: 0;
		transition-duration: 50ms;

		:global(.icon) {
			font-size: 1rem;
		}
		:global(.icon:first-child) {
			margin-inline-end: 0.5rem;
		}
		:global(.icon:last-child) {
			margin-inline-start: 0.5rem;
		}
	}

	th :global(.sorted) {
		background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		color: color-mix(in srgb, var(--color-text) 90%, transparent);
	}

	tbody tr {
		transition: opacity 150ms;

		&.idle {
			opacity: 0.5;
		}
	}

	td {
		padding: 0 0 0 2rem;

		&:first-child {
			padding-inline-start: 1.125rem;
		}
	}

	.name {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 500;
		white-space: nowrap;
	}

	.dot {
		display: inline-flex;
	}

	.text {
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.actions {
		display: flex;
		justify-content: end;
		align-items: center;
		gap: 0.25rem;
		padding-inline-end: 0.75rem;

		:global(.icon) {
			font-size: 1.1em;
		}
		:global(.failed) {
			color: var(--color-crit);
		}
	}

	.empty {
		height: 9.25rem;
		padding: 0;
		text-align: center;
	}

	.loading {
		display: inline-flex;
		font-size: 2.5rem;
		opacity: 0.6;
	}

	@media (width < 48rem) {
		.head :global(.filter) {
			width: 100%;
		}
	}
</style>
