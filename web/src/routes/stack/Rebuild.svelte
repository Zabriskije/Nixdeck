<!-- The rebuild started from this page, or the last one when the page opened, if it runs or
failed: its output as it comes, and how it ended, over the card it sits in. Once its state has scrolled away, the pill keeps
it in view; once it ends, it can be closed. -->
<script lang="ts">
	import type { Run } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import LogLines from '#lib/components/LogLines.svelte';
	import { AlertIcon, CloseIcon, DoneIcon, RebuiltIcon } from '#lib/icons.ts';

	let {
		run = $bindable(),
		closed = $bindable(false)
	}: {
		run: Run | null;
		/** The output was put away; it opens again with the next run. */
		closed?: boolean;
	} = $props();

	type Line = { t: number; msg: string; c: string };
	let lines = $state<Line[]>([]);

	let box = $state<HTMLElement>();
	let head = $state<HTMLElement>();
	/** Whether the state has scrolled away above. */
	let away = $state(false);
	const place = () => {
		if (box && head) away = box.scrollTop > head.offsetTop + head.offsetHeight / 2;
	};

	// One stream per run: the one already going when the page opens, then each started here. Only
	// a new start opens another, not the run's own updates.
	const wanted = $derived(run?.started);
	$effect(() => {
		const started = wanted;
		const source = new EventSource('/api/rebuild');
		let first = true;
		source.addEventListener('run', (e) => {
			const now: Run = JSON.parse(e.data);
			// On opening, a run that ended well is not shown: one that failed is, until another.
			if (first && started === undefined && now.state !== 'running' && now.state !== 'failed') {
				source.close();
				return;
			}
			if (first) {
				lines = [];
				closed = false;
				away = false;
			}
			const opening = first;
			first = false;
			run = now;
			// For a run already ended, its output comes after this state, and the stream ends with
			// the state again.
			if (!opening && now.state !== 'running') source.close();
		});
		const add = (more: Line[]) => (lines = [...lines, ...more]);
		source.addEventListener('past', (e) => add(JSON.parse(e.data).lines));
		source.addEventListener('lines', (e) => add(JSON.parse(e.data)));
		source.addEventListener('error', () => source.close());
		return () => source.close();
	});
</script>

{#snippet status()}
	{#if run?.state === 'running'}
		<span class="hammer"><RebuiltIcon /></span><span class="trim-text">Rebuilding…</span>
	{:else if run?.state === 'succeeded'}
		<DoneIcon /><span class="trim-text">Rebuilt</span>
	{:else}
		<AlertIcon /><span class="trim-text">Rebuild failed</span>
	{/if}
{/snippet}

{#snippet pill()}<span class="state {run?.state}">{@render status()}</span>{/snippet}

{#if run && run.state !== 'idle' && !closed}
	<div class="rebuild">
		<LogLines class="rebuild-lines" bind:box onscroll={place} pill={away ? pill : undefined}>
			<p class="state head {run.state}" bind:this={head}>{@render status()}</p>
			{#each lines as line, i (line.c)}
				<div class="line" class:trim-text-end={i === lines.length - 1}>{line.msg}</div>
			{/each}
		</LogLines>
		{#if run.state !== 'running'}
			<Button
				class="close"
				size="square"
				floating
				aria-label="Close"
				onclick={() => (closed = true)}><CloseIcon /></Button
			>
		{/if}
	</div>
{/if}

<style>
	/* Over the whole card, its padding below the lines' own. */
	.rebuild {
		display: grid;
		position: absolute;
		inset: 0;
		z-index: 2;
		background: var(--color-card);

		:global(.close) {
			position: absolute;
			top: calc(var(--card-padding) - 0.375rem);
			inset-inline-end: calc(var(--card-padding) - 0.375rem);
			z-index: 1;
		}
	}

	.state {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 500;

		&.head {
			display: flex;
			margin-bottom: 1.125rem;
			font-family: var(--font-sans);
			font-size: 1rem;
			line-height: 1.5;
		}

		&.succeeded {
			color: var(--color-good);
		}
		&.failed {
			color: var(--color-crit);
		}
	}

	/* Raised upright, then down on its head, again and again. */
	.hammer {
		display: inline-flex;

		:global(svg) {
			transform-origin: 18% 82%;
			animation: strike 0.42s infinite;
		}
	}

	@keyframes strike {
		0%,
		100% {
			rotate: -45deg;
			animation-timing-function: ease-in;
		}
		45% {
			rotate: 0deg;
			animation-timing-function: ease-in-out;
		}
	}

	:global(.rebuild-lines) {
		padding-top: var(--card-padding);
		padding-inline: var(--card-padding);
	}

	.line {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
</style>
