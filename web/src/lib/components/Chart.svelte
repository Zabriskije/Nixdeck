<script lang="ts" module>
	export type Series = {
		label: string;
		/** One value per time; undefined leaves a gap. */
		values: (number | undefined)[];
		/** A CSS color. */
		color: string;
	};
</script>

<script lang="ts">
	/**
	 * A small area chart of one or more series over the last span. Hovering shows the moment under
	 * the pointer with its values; charts bound to the same `hover` show the same moment.
	 */
	let {
		times,
		series,
		span,
		format,
		min,
		floor = 0,
		hover = $bindable(null)
	}: {
		/** Milliseconds since 1970, oldest first. */
		times: number[];
		series: Series[];
		/** How much time the chart spans, in milliseconds, ending at the last time. */
		span: number;
		format: (value: number) => string;
		/** The bottom of the scale; the lowest value when not given, 0 when that is not below 0. */
		min?: number;
		/** The top of the scale is never below this, so a quiet series stays low. */
		floor?: number;
		/** The moment hovered, in milliseconds. */
		hover?: number | null;
	} = $props();

	const id = $props.id();
	const width = 1000;
	const height = 100;
	/** Points further apart than this are a gap: the server missed readings, or was off. */
	const gap = 20_000;

	const end = $derived(times.at(-1) ?? 0);
	const start = $derived(end - span);
	const range = $derived.by(() => {
		let low = Infinity;
		let high = floor;
		for (const s of series)
			for (const v of s.values) {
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
		height - ((v - range.bottom) / (range.top - range.bottom)) * height * 0.9;

	/** The line and the area under it, broken at gaps. */
	function paths(values: (number | undefined)[]) {
		let line = '';
		let area = '';
		let run: [number, number][] = [];
		const close = () => {
			if (run.length) {
				const pts = run.map(([px, py]) => `${px.toFixed(1)},${py.toFixed(1)}`).join(' L');
				line += `M${pts}`;
				area += `M${run[0][0].toFixed(1)},${height} L${pts} L${run.at(-1)![0].toFixed(1)},${height} Z`;
			}
			run = [];
		};
		values.forEach((v, i) => {
			if (v === undefined || (i > 0 && times[i] - times[i - 1] > gap)) close();
			if (v !== undefined) run.push([x(times[i]), y(v)]);
		});
		close();
		return { line, area };
	}

	const drawn = $derived(series.map((s) => ({ ...s, ...paths(s.values) })));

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

	function onpointermove(e: PointerEvent) {
		if (!box || !times.length) return;
		const r = box.getBoundingClientRect();
		const t = start + ((e.clientX - r.left) / r.width) * span;
		hover = times[nearest(t)];
		inside = true;
	}

	function onpointerleave() {
		inside = false;
		hover = null;
	}

	$effect(() => {
		if (!tip) return;
		const open = tip.matches(':popover-open');
		if (inside && index !== undefined && !open) tip.showPopover();
		if ((!inside || index === undefined) && open) tip.hidePopover();
	});

	const time = (t: number) => new Date(t).toLocaleTimeString(undefined, { timeStyle: 'medium' });
	const pct = (v: number) => `${(x(v) / width) * 100}%`;
</script>

<div class="chart" bind:this={box} {onpointermove} {onpointerleave} role="presentation">
	<svg viewBox="0 0 {width} {height}" preserveAspectRatio="none" aria-hidden="true">
		{#each drawn as s (s.label)}
			<path class="area" d={s.area} fill={s.color} />
			<path class="line" d={s.line} stroke={s.color} />
		{/each}
	</svg>
	{#if index !== undefined}
		<span class="cursor" style:left={pct(times[index])} style:anchor-name="--chart-{id}"></span>
		{#each series as s (s.label)}
			{@const v = s.values[index]}
			{#if v !== undefined}
				<span
					class="dot"
					style:left={pct(times[index])}
					style:top="{(y(v) / height) * 100}%"
					style:background={s.color}
				></span>
			{/if}
		{/each}
	{/if}
	<div bind:this={tip} class="popover tip" popover="manual" style:position-anchor="--chart-{id}">
		{#if index !== undefined}
			<span class="when">{time(times[index])}</span>
			{#each series as s (s.label)}
				{@const v = s.values[index]}
				<span class="row">
					<span class="swatch" style:background={s.color}></span>
					<span class="label">{s.label}</span>
					<span class="value tabular">{v === undefined ? '–' : format(v)}</span>
				</span>
			{/each}
		{/if}
	</div>
</div>

<style>
	.chart {
		position: relative;
		height: 2.75rem;
	}

	svg {
		display: block;
		width: 100%;
		height: 100%;
		overflow: visible;
	}

	.area {
		fill-opacity: 0.3;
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
		width: 1px;
		background: var(--color-border);
		pointer-events: none;
	}

	.dot {
		position: absolute;
		width: 0.5rem;
		height: 0.5rem;
		border: 1.5px solid var(--color-card);
		border-radius: 50%;
		translate: -50% -50%;
		pointer-events: none;
	}

	.tip {
		inset: auto;
		/* Beside the cursor, not over the numbers above the chart. */
		position-area: right;
		position-try-fallbacks: left;
		gap: 0.375rem;
		min-width: 8rem;
		margin: 0 0.75rem;
		padding: 0.375rem 0.625rem;
		font-size: 0.75rem;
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
		gap: 0.5rem;
		line-height: 1;
	}

	.swatch {
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 2px;
	}

	.label {
		color: var(--color-muted);
	}

	.value {
		margin-inline-start: auto;
		font-weight: 500;
	}
</style>
