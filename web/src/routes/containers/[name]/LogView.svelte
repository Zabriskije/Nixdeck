<!-- A container's log, or a group's (its containers' together, each line led by its container's
     name): the latest lines since a chosen time, older ones a page at a time when
     scrolled to the top, then each new one as it comes. A click on a line copies it, unless it
     ends a selection. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import Filter from '#lib/components/Filter.svelte';
	import LogLines from '#lib/components/LogLines.svelte';
	import Select from '#lib/components/Select.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import { copy } from '#lib/clipboard.ts';
	import { dayName } from '#lib/format.ts';
	import { LatestIcon } from '#lib/icons.ts';
	import { tick } from 'svelte';
	import { level, plain, segments, type Level, type Segment } from '#lib/logs.ts';
	import { now } from '#lib/now.svelte.ts';
	import { displayName } from '#lib/units.ts';

	let { unit }: { unit: string } = $props();
	/** A group's target: its containers' lines, each with its name in a column of its own. */
	const group = $derived(unit.endsWith('.target'));

	/** u: the line's container, in a group's log. */
	type Entry = { t: number; msg: string; c: string; u?: string };
	type Page = { lines: Entry[]; more: boolean };
	type Line = {
		id: number;
		t: number;
		/** Where it is in the journal, to read older lines from. */
		cursor: string;
		text: string;
		/** Its container's name, in a group's log. */
		from?: string;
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
		batch.map(({ t, msg, c, u }) => ({
			id: next++,
			t,
			cursor: c,
			from: u && displayName({ name: u }),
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

	/** As wide as the longest container's name, so the texts start in one column. */
	const fromWidth = $derived(lines.reduce((w, l) => Math.max(w, l.from?.length ?? 0), 0));

	const shown = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		return needle
			? lines.filter((l) => `${l.from ?? ''} ${l.text}`.toLowerCase().includes(needle))
			: lines;
	});

	// Stays at the newest line until scrolled up, and again once scrolled back down.
	let box = $state<HTMLElement>();
	let following = $state(true);

	/** The day of the lines at the top, once its divider has scrolled away. */
	let today = $state<string>();

	/** Shows the day in the pill, and reads older lines when near the top. */
	function place() {
		if (!box) return;
		const top = box.scrollTop;
		let label: string | undefined;
		for (const divider of box.querySelectorAll<HTMLElement>('.day')) {
			if (divider.offsetTop + divider.offsetHeight / 2 > top) break;
			label = divider.textContent ?? undefined;
		}
		today = label;
		if (top < 300) older();
	}

	$effect(() => {
		void shown;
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

{#snippet dayPill()}{today}{/snippet}

<Card class="log-view" padding="none" style="--from-width: {fromWidth}ch">
	<CardHead title="Live Logs" class="log-head">
		{#snippet tools()}
			<span id="log-since" class="sr-only">Since</span>
			<div class="since">
				<Select labelledby="log-since" options={choices} bind:value={since} />
			</div>
			<Filter bind:value={filter} />
		{/snippet}
	</CardHead>
	<div class="frame">
		<LogLines
			class="log-lines-view"
			bind:box
			bind:following
			onscroll={place}
			pill={today ? dayPill : undefined}
		>
			{#if failed}
				<p class="empty">Could not read the logs.</p>
			{:else if !loaded}
				<p class="empty"><Spinner placeholder /></p>
			{:else if !shown.length && !more}
				<p class="empty">{lines.length ? 'No lines match.' : 'Nothing logged in this time.'}</p>
			{:else if loadingOlder}
				<p class="edge"><Spinner /></p>
			{:else if !more}
				<p class="edge"><span class="trim-text">Nothing older in this time</span></p>
			{/if}
			{#each shown as line, i (line.id)}
				{@const last = i === shown.length - 1}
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
					<span class="time">
						<span class:gone={copied === line.id} class:trim-text-end={last}>{time(line.t)}</span>
						{#if copied === line.id}<span class="copied" class:trim-text-end={last}>COPIED</span
							>{/if}
					</span>
					{#if group}<span class="from" class:trim-text-end={last}>{line.from}</span>{/if}
					<span class="text" class:trim-text-end={last}
						>{#each line.segments as s, i (i)}<span
								style:color={s.color}
								class:bold={s.bold}
								class:dim={s.dim}>{s.text}</span
							>{/each}</span
					>
				</div>
			{/each}
		</LogLines>
		{#if !following}
			<Button class="latest" floating onclick={() => (following = true)} label="Latest"
				><LatestIcon /></Button
			>
		{/if}
	</div>
</Card>

<style>
	:global(.log-view) {
		overflow: hidden;
	}

	/* The card has no padding, so the lines below reach its edges. */
	:global(.log-head) {
		padding: var(--card-padding) var(--card-padding) 0;
	}

	/* As wide as its longest choice. */
	.since {
		--since-width: 11.5rem;

		width: var(--since-width);
	}

	.frame {
		position: relative;
		border-top: 1px solid var(--color-divider);
	}

	:global(.log-lines-view) {
		position: relative;
		/* stylelint-disable-next-line declaration-property-unit-disallowed-list -- the view's size, not a space */
		height: min(36rem, 65vh);
		padding-top: var(--space-2);
	}

	.line {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: var(--space-5);

		&:has(.from) {
			grid-template-columns: auto var(--from-width) 1fr;
		}
		padding: var(--space-px) var(--card-padding);
		cursor: pointer;

		/* The box's padding below is the card's: this one would add to it. */
		&:last-child {
			padding-bottom: 0;
		}

		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-muted-bg) 20%, transparent);
			}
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
		gap: var(--space-3);
		/* Apart from the line above. */
		padding: calc(var(--space-2) + var(--space-1-5)) var(--card-padding) var(--space-1-5);
		color: var(--color-muted);
		font-family: var(--font-sans);
		font-size: var(--text-xs);
		line-height: var(--leading-xs);
		font-weight: 500;

		&::after {
			content: '';
			flex: 1;
			height: var(--space-px);
			background: var(--color-divider);
		}

		&:first-child,
		.edge + & {
			padding-top: var(--space-1-5);
		}
	}

	.edge {
		display: flex;
		justify-content: center;
		/* As far from the top as the card's edge, after the list's own 0.5rem. */
		padding: calc(var(--card-padding) - var(--space-2)) 0 var(--space-4);
		color: var(--color-muted);
		font-family: var(--font-sans);
		font-size: var(--text-xs);
		line-height: var(--leading-xs);
	}

	.time {
		display: grid;
		color: var(--color-code-line-number);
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

	/* Muted like the time, also on a line an error or warning colors. */
	.from {
		color: var(--color-code-line-number);
		white-space: nowrap;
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
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
	}

	.frame :global(.latest) {
		position: absolute;
		inset-inline-end: var(--card-padding);
		bottom: var(--card-padding);
	}

	@media (width < 48rem) {
		/* On a line of its own, above the filter. */
		.since {
			order: -2;
			width: 100%;
		}
	}
</style>
