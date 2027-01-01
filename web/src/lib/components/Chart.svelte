<script lang="ts" module>
	export type Series = {
		label: string;
		/** One value per time; undefined leaves a gap. */
		values: (number | undefined)[];
		/** A CSS color. */
		color: string;
		/** For a stacked part, one per time: whether it was not running then, or failed, so the
		 * tooltip lists it with a dash. */
		off?: ('off' | 'failed' | undefined)[];
	};
</script>

<script lang="ts">
	import { none } from '#lib/format.ts';
	import { ms } from '#lib/motion.ts';

	/**
	 * A small area chart of one or more series over the last span, and of parts stacked one on
	 * another under them. Hovering shows the moment under the pointer with its values; charts bound
	 * to the same `hover` show the same moment.
	 */
	let {
		times,
		series,
		stack = [],
		whole,
		span,
		format,
		min,
		floor = 0,
		hover = $bindable(null)
	}: {
		/** Milliseconds since 1970, oldest first. */
		times: number[];
		series: Series[];
		/** Parts of the first series, drawn stacked from the bottom. */
		stack?: Series[];
		/** The parts' total, drawn as one area in place of each part; the tooltip still lists each,
		 * in its color. */
		whole?: Series;
		/** How much time the chart spans, in milliseconds, ending at the last time. */
		span: number;
		format: (value: number) => string;
		/** The bottom of the scale; the lowest value when not given, 0 when that is not below 0. */
		min?: number;
		/** The top of the scale is never below this, so a quiet series stays low: the whole it is a
		 * part of, where there is one (100 for a percent). */
		floor?: number;
		/** The moment hovered, in milliseconds. */
		hover?: number | null;
	} = $props();

	const id = $props.id();
	const width = 1000;
	const height = 100;
	/** Room under the lowest value, so a line along the bottom is not half outside the box. */
	const inset = 2;
	/** Points further apart than this are a gap: the server missed readings, or was off. With no
	 * page open it reads once a minute. */
	const gap = 90_000;

	/** Where each stacked part ends: the sum of it and the ones below. A time where no part is
	 * known is a gap. */
	const tops = $derived.by(() => {
		let sum: (number | undefined)[] = times.map(() => undefined);
		return stack.map((s) => {
			sum = sum.map((before, i) => {
				const v = s.values[i];
				return v === undefined ? before : (before ?? 0) + v;
			});
			return sum;
		});
	});

	const end = $derived(times.at(-1) ?? 0);
	const start = $derived(end - span);
	const range = $derived.by(() => {
		let low = Infinity;
		let high = floor;
		for (const values of [...series.map((s) => s.values), ...(whole ? [whole.values] : tops)])
			for (const v of values) {
				if (v === undefined) continue;
				low = Math.min(low, v);
				high = Math.max(high, v);
			}
		const bottom = min ?? (low < Infinity && low < 0 ? low : 0);
		return { bottom, top: high > bottom ? high : bottom + 1 };
	});

	const x = (t: number) => ((t - start) / span) * width;
	// A little room above the highest value, so the line never runs along the top edge.
	const y = (v: number) =>
		height - inset - ((v - range.bottom) / (range.top - range.bottom)) * height * 0.9;

	const point = (px: number, py: number) => `${px.toFixed(1)},${py.toFixed(1)}`;

	/** The line along values and the area down to below (or the bottom), broken at gaps. */
	function paths(values: (number | undefined)[], below?: (number | undefined)[]) {
		let line = '';
		let area = '';
		let run: number[] = [];
		const close = () => {
			if (run.length) {
				const top = run.map((i) => point(x(times[i]), y(values[i]!))).join(' L');
				const bottom = run
					.toReversed()
					.map((i) => point(x(times[i]), below ? y(below[i] ?? range.bottom) : height))
					.join(' L');
				line += `M${top}`;
				area += `M${top} L${bottom} Z`;
			}
			run = [];
		};
		values.forEach((v, i) => {
			if (v === undefined || (i > 0 && times[i] - times[i - 1] > gap)) close();
			if (v !== undefined) run.push(i);
		});
		close();
		return { line, area };
	}

	const drawn = $derived([
		...series.map((s) => ({ ...s, ...paths(s.values) })),
		...(whole
			? [{ ...whole, ...paths(whole.values) }]
			: stack.map((s, n) => ({ ...s, ...paths(tops[n], tops[n - 1]) })))
	]);

	/** The index of the time nearest to t. */
	function nearest(t: number) {
		let lo = 0;
		let hi = times.length - 1;
		while (lo < hi) {
			const mid = (lo + hi) >> 1;
			if (times[mid] < t) lo = mid + 1;
			else hi = mid;
		}
		return lo > 0 && t - times[lo - 1] < times[lo] - t ? lo - 1 : lo;
	}

	const index = $derived.by(() => {
		if (hover === null || !times.length || hover < start - gap || hover > end + gap)
			return undefined;
		const i = nearest(hover);
		return Math.abs(times[i] - hover) <= gap ? i : undefined;
	});

	let box = $state<HTMLElement>();
	let tip = $state<HTMLElement>();
	let inside = $state(false);
	// A mouse waits as a tooltip does before the moment shows; a finger sees it at once.
	let mouse = false;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function onpointermove(e: PointerEvent) {
		if (!box || !times.length) return;
		mouse = e.pointerType === 'mouse';
		const r = box.getBoundingClientRect();
		const t = start + ((e.clientX - r.left) / r.width) * span;
		hover = times[nearest(t)];
		inside = true;
	}

	function onpointerleave() {
		inside = false;
		hover = null;
	}

	// A finger shows the moment only while it touches: a tap leaves no hover to end it.
	function onpointerdown(e: PointerEvent) {
		if (e.pointerType !== 'mouse') onpointermove(e);
	}

	function onpointerup(e: PointerEvent) {
		if (e.pointerType !== 'mouse') onpointerleave();
	}

	$effect(() => {
		if (!tip) return;
		const open = tip.matches(':popover-open');
		if (inside && index !== undefined) {
			if (!open && !timer)
				timer = setTimeout(
					() => {
						timer = undefined;
						tip?.showPopover();
					},
					mouse ? ms('--delay-tooltip') : 0
				);
			return;
		}
		clearTimeout(timer);
		timer = undefined;
		if (open) tip.hidePopover();
	});

	$effect(() => () => clearTimeout(timer));

	/** The stacked parts at the hovered moment, largest first, then those not running. */
	const parts = $derived.by(() => {
		if (index === undefined) return [];
		const i = index;
		const on = stack
			.map((s) => ({
				label: s.label,
				color: whole ? undefined : s.color,
				value: s.values[i],
				failed: false
			}))
			.filter((p): p is typeof p & { value: number } => p.value !== undefined)
			.toSorted((a, b) => b.value - a.value);
		const off = stack
			.filter((s) => s.values[i] === undefined && s.off?.[i])
			.map((s) => ({
				label: s.label,
				color: undefined,
				value: undefined,
				failed: s.off?.[i] === 'failed'
			}));
		return [...on, ...off];
	});

	const time = (t: number) => new Date(t).toLocaleTimeString(undefined, { timeStyle: 'medium' });
	const pct = (v: number) => `${(x(v) / width) * 100}%`;
</script>

<div
	class={['chart', { alone: !stack.length }]}
	bind:this={box}
	{onpointermove}
	{onpointerleave}
	{onpointerdown}
	{onpointerup}
	onpointercancel={onpointerup}
	role="presentation"
>
	<svg viewBox="0 0 {width} {height}" preserveAspectRatio="none" aria-hidden="true">
		{#each drawn as s, n (n)}
			<path class={['area', { part: n >= series.length }]} d={s.area} fill={s.color} />
			<path class="line" d={s.line} stroke={s.color} />
		{/each}
	</svg>
	{#if index !== undefined}
		<span class="cursor" style:left={pct(times[index])} style:anchor-name="--chart-{id}"></span>
		{#each series as s (s.label)}
			{const v = $derived(s.values[index])}
			{#if v !== undefined}
				<span
					class="dot"
					style:left={pct(times[index])}
					style:top="{(y(v) / height) * 100}%"
					style:background={s.color}
				></span>
			{/if}
		{/each}
		{const top = $derived(whole?.values[index])}
		{#if top !== undefined}
			<span
				class="dot"
				style:left={pct(times[index])}
				style:top="{(y(top) / height) * 100}%"
				style:background={whole?.color}
			></span>
		{/if}
	{/if}
	<div bind:this={tip} class="popover tip" popover="manual" style:position-anchor="--chart-{id}">
		{#if index !== undefined}
			<span class="when">{time(times[index])}</span>
			{#each series as s (s.label)}
				{const v = $derived(s.values[index])}
				<span class="row">
					<span class="swatch area" style:--swatch={s.color}></span>
					<span class="label">{s.label}</span>
					<span class="value">{v === undefined ? none : format(v)}</span>
				</span>
			{/each}
			{#if parts.length}
				<span class="parts">
					{#if whole}
						{const v = $derived(whole.values[index])}
						<span class="row">
							<span class="swatch part" style:--swatch={whole.color}></span>
							<span class="label">{whole.label}</span>
							<span class="value">{v === undefined ? none : format(v)}</span>
						</span>
					{/if}
					{#each parts as p (p.label)}
						<span class="row">
							<span class={['swatch', { blank: !p.color }]} style:--swatch={p.color}></span>
							<span class={['label', { failed: p.failed }]}>{p.label}</span>
							{#if p.value === undefined}
								<span class="value label">{none}</span>
							{:else}
								<span class="value">{format(p.value)}</span>
							{/if}
						</span>
					{/each}
				</span>
			{/if}
		{/if}
	</div>
</div>

<style>
	.chart {
		--area: 30%;
		position: relative;
		height: var(--space-11);
		/* A finger moves along the chart sideways, and scrolls the page up and down. */
		touch-action: pan-y;
		user-select: none;
		-webkit-touch-callout: none;

		/* Without the parts' fuller area inside, a light one alone looks fainter than the others. */
		&.alone {
			--area: 45%;
		}
	}

	svg {
		display: block;
		width: 100%;
		height: 100%;
		overflow: visible;
		/* The line may go past the top and bottom by half its width; a point outside the span
		   must not show beside the chart. */
		clip-path: inset(-0.5rem 0);
	}

	.area {
		fill-opacity: var(--area);

		&.part {
			fill-opacity: 0.55;
		}
	}

	.line {
		fill: none;
		stroke-width: 1.5;
		stroke-linejoin: round;
		vector-effect: non-scaling-stroke;
	}

	.cursor {
		position: absolute;
		top: 0;
		bottom: 0;
		width: var(--space-px);
		translate: -50%;
		background: var(--color-border);
		pointer-events: none;
	}

	.dot {
		position: absolute;
		width: var(--space-2);
		height: var(--space-2);
		border: 1.5px solid var(--color-card);
		border-radius: var(--radius-full);
		translate: -50% -50%;
		pointer-events: none;
	}

	.tip {
		inset: auto;
		/* Under the chart, so it hides neither the chart nor the numbers above; it keeps its width
		   and moves aside at the window's edges rather than shrinking. */
		position-area: bottom;
		position-try-fallbacks:
			bottom span-left,
			bottom span-right,
			top,
			top span-left,
			top span-right;

		/* A finger on the chart hides what is under it. */
		@media (pointer: coarse) {
			position-area: top;
			position-try-fallbacks:
				top span-left,
				top span-right,
				bottom,
				bottom span-left,
				bottom span-right;
		}

		width: max-content;
		gap: var(--space-1-5);
		min-width: var(--space-32);
		/* stylelint-disable-next-line nixdeck/margin-from-parent -- the gap to its anchor, on whichever side it goes */
		margin: var(--space-2);
		--inset: var(--space-2-5);

		padding: var(--space-1-5) var(--inset);
		/* The time on top keeps the air of its line: the same below, so the edges read even. */
		padding-bottom: calc(var(--space-1-5) + (1lh - 1em) / 2);
		font-size: var(--text-xs);
		line-height: var(--leading-xs);
		pointer-events: none;

		&:popover-open {
			display: grid;
		}
	}

	.when {
		font-weight: 500;
	}

	.row {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		line-height: 1;
	}

	/* Like the chart: the area's fill with its line around it; separate parts are solid. */
	.swatch {
		width: var(--space-2-5);
		height: var(--space-2-5);
		border-radius: var(--radius-xs);
		background: var(--swatch);

		&.area,
		&.part {
			border: 1px solid var(--swatch);
		}

		&.area {
			background: color-mix(in oklch, var(--swatch) var(--area), transparent);
		}

		&.part {
			background: color-mix(in oklch, var(--swatch) 55%, transparent);
		}

		&.blank {
			visibility: hidden;
		}
	}

	/* Its line runs edge to edge, past the box's padding. */
	.parts {
		display: grid;
		gap: var(--space-1-5);
		margin-inline: calc(-1 * var(--inset));
		padding: var(--space-1-5) var(--inset) 0;
		border-top: 1px solid var(--color-border);
	}

	.label {
		color: var(--color-muted);

		&.failed {
			color: var(--color-crit);
		}
	}

	.value {
		margin-inline-start: auto;
		font-weight: 500;
	}
</style>
