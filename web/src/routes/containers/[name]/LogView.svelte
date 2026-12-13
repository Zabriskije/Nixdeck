<!-- A container's log: the latest lines since a chosen time, older ones a page at a time when
     scrolled to the top, then each new one as it comes. A click on a line copies it, unless it
     ends a selection. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import Filter from '#lib/components/Filter.svelte';
	import Select from '#lib/components/Select.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import { copy } from '#lib/clipboard.ts';
	import { dayName } from '#lib/format.ts';
	import { LatestIcon } from '#lib/icons.ts';
	import { tick } from 'svelte';
	import { level, plain, segments, type Level, type Segment } from '#lib/logs.ts';
	import { now } from '#lib/now.svelte.ts';

	let { unit }: { unit: string } = $props();

	type Entry = { t: number; msg: string; c: string };
	type Page = { lines: Entry[]; more: boolean };
	type Line = {
		id: number;
		t: number;
		/** Where it is in the journal, to read older lines from. */
		cursor: string;
		text: string;
		level?: Level;
		segments: Segment[];
	};

	/** The most lines kept as new ones come; the oldest go first. */
	const keep = 20_000;

	const choices: ['15m' | '1h' | '6h' | '24h' | '168h', string][] = [
		['15m', 'Last 15 minutes'],
		['1h', 'Last hour'],
		['6h', 'Last 6 hours'],
		['24h', 'Last day'],
		['168h', 'Last week']
	];
	let since = $state<(typeof choices)[number][0]>('1h');
	let filter = $state('');

	let lines = $state.raw<Line[]>([]);
	/** There are older lines in the time chosen. */
	let more = $state(false);
	let loaded = $state(false);
	let loadingOlder = $state(false);
	let failed = $state(false);

	let next = 0;
	const read = (batch: Entry[]): Line[] =>
		batch.map(({ t, msg, c }) => ({
			id: next++,
			t,
			cursor: c,
			text: plain(msg),
			level: level(msg),
			segments: segments(msg)
		}));

	const base = $derived(`/api/units/${encodeURIComponent(unit)}/logs`);

	$effect(() => {
		const source = new EventSource(`${base}?since=${encodeURIComponent(since)}`);
		lines = [];
		loaded = false;
		failed = false;
		following = true;
		source.addEventListener('error', () => {
			if (source.readyState === EventSource.CLOSED) failed = true;
		});
		// First, and again after a dropped connection: the lines start over.
		source.addEventListener('past', (e) => {
			const page: Page = JSON.parse(e.data);
			lines = read(page.lines);
			more = page.more;
			loaded = true;
		});
		source.addEventListener('lines', (e) => {
			const all = [...lines, ...read(JSON.parse(e.data))];
			if (all.length > keep) more = true;
			lines = all.slice(-keep);
		});
		return () => source.close();
	});

	/** Reads the page before the oldest line, and keeps the lines in view where they were. */
	async function older() {
		const oldest = lines[0];
		if (loadingOlder || !more || !oldest || !box) return;
		loadingOlder = true;
		const at = base;
		try {
			const res = await fetch(
				`${at}/older?cursor=${encodeURIComponent(oldest.cursor)}&since=${encodeURIComponent(since)}`
			);
			if (!res.ok || at !== base || lines[0] !== oldest) return;
			const page: Page = await res.json();
			const height = box.scrollHeight;
			lines = [...read(page.lines), ...lines];
			more = page.more;
			await tick();
			box.scrollTop += box.scrollHeight - height;
		} finally {
			loadingOlder = false;
		}
		place();
	}

	const shown = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		return needle ? lines.filter((l) => l.text.toLowerCase().includes(needle)) : lines;
	});

	// Stays at the newest line until scrolled up, and again once scrolled back down.
	let box = $state<HTMLElement>();
	let following = $state(true);

	/** The day of the lines at the top, once its divider has scrolled away. */
	let pill = $state<string>();

	/** Shows the day in the pill, and reads older lines when near the top. */
	function place() {
		if (!box) return;
		const top = box.scrollTop;
		let label: string | undefined;
		for (const divider of box.querySelectorAll<HTMLElement>('.day')) {
			if (divider.offsetTop + divider.offsetHeight / 2 > top) break;
			label = divider.textContent ?? undefined;
		}
		pill = label;
		if (top < 300) older();
	}

	function onscroll() {
		if (!box) return;
		following = box.scrollHeight - box.scrollTop - box.clientHeight < 24;
		place();
	}

	function latest() {
		box?.scrollTo({ top: box.scrollHeight });
		following = true;
	}

	$effect(() => {
		void shown;
		if (!box) return;
		if (following) box.scrollTop = box.scrollHeight;
		tick().then(place);
	});

	let copied = $state<number>();
	let copiedTimer: ReturnType<typeof setTimeout> | undefined;

	async function onclick(line: Line) {
		if (getSelection()?.toString()) return;
		if (!(await copy(line.text))) return;
		copied = line.id;
		clearTimeout(copiedTimer);
		copiedTimer = setTimeout(() => (copied = undefined), 1500);
	}

	const time = (t: number) => new Date(t).toLocaleTimeString(undefined, { timeStyle: 'medium' });
	const dayOf = (t: number) => new Date(t).toDateString();

	const day = (t: number) => dayName(t, now.current);
</script>

<Card class="log-view">
	<div class="head">
		<div class="title">
			<h2>Logs</h2>
			<p>What the container writes, as it comes.</p>
		</div>
		<span id="log-since" class="sr-only">Since</span>
		<div class="since"><Select labelledby="log-since" options={choices} bind:value={since} /></div>
		<Filter class="log-filter" bind:value={filter} />
	</div>
	<div class="frame">
		<div class="lines" bind:this={box} {onscroll} role="log">
			{#if failed}
				<p class="empty">Could not read the logs.</p>
			{:else if !loaded}
				<p class="empty"><span class="loading"><Spinner /></span></p>
			{:else if !shown.length && !more}
				<p class="empty">{lines.length ? 'No lines match.' : 'Nothing logged in this time.'}</p>
			{:else if loadingOlder}
				<p class="edge"><Spinner /></p>
			{:else if !more}
				<p class="edge">Nothing older in this time</p>
			{/if}
			{#each shown as line, i (line.id)}
				{#if i === 0 || dayOf(line.t) !== dayOf(shown[i - 1].t)}
					<div class="day"><span>{day(line.t)}</span></div>
				{/if}
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<div
					class="line {line.level ?? ''}"
					role="button"
					tabindex="-1"
					onclick={() => onclick(line)}
				>
					<span class="time tabular">
						<span class:gone={copied === line.id}>{time(line.t)}</span>
						{#if copied === line.id}<span class="copied">COPIED</span>{/if}
					</span>
					<span class="text"
						>{#each line.segments as s, i (i)}<span
								style:color={s.color}
								class:bold={s.bold}
								class:dim={s.dim}>{s.text}</span
							>{/each}</span
					>
				</div>
			{/each}
		</div>
		{#if pill}<span class="pill" aria-hidden="true">{pill}</span>{/if}
		{#if !following}
			<Button class="latest" onclick={latest}><LatestIcon />Latest</Button>
		{/if}
	</div>
</Card>

<style>
	:global(.log-view) {
		padding: 1.5rem 0 0;
		overflow: hidden;
	}

	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 0.75rem;
		margin-bottom: 1rem;
		padding: 0 1.5rem;
	}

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

	.title p {
		color: var(--color-muted);
		font-size: 0.875rem;
	}

	.since {
		width: 11.5rem;
	}

	.head :global(.log-filter) {
		width: 20rem;
	}

	.frame {
		position: relative;
		border-top: 1px solid var(--color-divider);
	}

	.lines {
		position: relative;
		height: min(36rem, 65vh);
		padding: 0.5rem 0;
		overflow: auto;
		font-family: var(--font-mono);
		font-size: 0.8125rem;
		line-height: 1.25rem;
	}

	.line {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 1.25rem;
		padding: 0.0625rem 1.75rem;
		cursor: pointer;

		&:hover {
			background: color-mix(in srgb, var(--color-muted-bg) 20%, transparent);
		}

		&.error .text {
			color: var(--color-crit);
		}

		&.warn .text {
			color: var(--color-warn);
		}
	}

	/* Where a day starts; once it scrolls away, the pill keeps its name in view. */
	.day {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		margin-top: 0.5rem;
		padding: 0.375rem 1.75rem;
		color: var(--color-muted);
		font-family: var(--font-sans);
		font-size: 0.75rem;
		font-weight: 500;

		&::after {
			content: '';
			flex: 1;
			height: 1px;
			background: var(--color-divider);
		}

		&:first-child,
		.edge + & {
			margin-top: 0;
		}
	}

	.pill {
		position: absolute;
		top: 0.5rem;
		inset-inline-start: calc(1.75rem - 0.5rem - 1px);
		z-index: 1;
		padding: 0.125rem 0.5rem;
		border: 1px solid var(--color-border);
		border-radius: 999px;
		background: var(--color-card);
		box-shadow: var(--shadow-xs);
		color: var(--color-muted);
		font-size: 0.75rem;
		font-weight: 500;
		line-height: 1.125rem;
	}

	.edge {
		display: flex;
		justify-content: center;
		padding: 0.25rem 0 0.5rem;
		color: var(--color-muted);
		font-family: var(--font-sans);
		font-size: 0.75rem;
	}

	.time {
		display: grid;
		color: var(--color-muted);
		white-space: nowrap;

		> * {
			grid-area: 1 / 1;
		}

		.gone {
			visibility: hidden;
		}

		.copied {
			justify-self: center;
			color: var(--color-good);
		}
	}

	.text {
		min-width: 0;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}

	.bold {
		font-weight: 600;
	}

	.dim {
		opacity: 0.6;
	}

	.empty {
		display: grid;
		place-items: center;
		height: 100%;
		color: var(--color-muted);
		font-family: var(--font-sans);
		font-size: 0.875rem;
	}

	.loading {
		display: inline-flex;
		font-size: 2.5rem;
		opacity: 0.6;
	}

	.frame :global(.latest) {
		position: absolute;
		inset-inline-end: 1.5rem;
		bottom: 1rem;
		box-shadow: var(--shadow-xs);
	}

	@media (width < 48rem) {
		.since,
		.head :global(.log-filter) {
			width: 100%;
		}
	}
</style>
