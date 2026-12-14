<!-- The rebuild started from this page, or one already running when it opened: its output as it
comes, and how it ended. -->
<script lang="ts">
	import type { Run } from '#lib/api.ts';
	import Card from '#lib/components/Card.svelte';
	import LogLines from '#lib/components/LogLines.svelte';
	import { AlertIcon, DoneIcon, RebuiltIcon } from '#lib/icons.ts';

	let { run = $bindable() }: { run: Run | null } = $props();

	type Line = { t: number; msg: string; c: string };
	let lines = $state<Line[]>([]);

	// One stream per run: the one already going when the page opens, then each started here. Only
	// a new start opens another, not the run's own updates.
	const wanted = $derived(run?.started);
	$effect(() => {
		const started = wanted;
		const source = new EventSource('/api/rebuild');
		let first = true;
		source.addEventListener('run', (e) => {
			const now: Run = JSON.parse(e.data);
			if (first && started === undefined && now.state !== 'running') {
				source.close();
				return;
			}
			if (first) lines = [];
			first = false;
			run = now;
			if (now.state !== 'running') source.close();
		});
		const add = (more: Line[]) => (lines = [...lines, ...more]);
		source.addEventListener('past', (e) => add(JSON.parse(e.data).lines));
		source.addEventListener('lines', (e) => add(JSON.parse(e.data)));
		source.addEventListener('error', () => source.close());
		return () => source.close();
	});
</script>

{#if run && run.state !== 'idle'}
	<Card class="rebuild">
		<p class="state {run.state}">
			{#if run.state === 'running'}
				<span class="hammer"><RebuiltIcon /></span><span class="trim-text">Rebuilding…</span>
			{:else if run.state === 'succeeded'}
				<DoneIcon /><span class="trim-text">Rebuilt</span>
			{:else}
				<AlertIcon /><span class="trim-text">Rebuild failed</span>
			{/if}
		</p>
		<LogLines class="rebuild-lines">
			{#each lines as line, i (line.c)}
				<div class="line" class:trim-text-end={i === lines.length - 1}>{line.msg}</div>
			{/each}
		</LogLines>
	</Card>
{/if}

<style>
	/* The padding below is the lines' own. */
	:global(.rebuild) {
		padding: var(--card-padding) var(--card-padding) 0;
	}

	.state {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 1.125rem;
		font-weight: 500;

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
		max-height: 24rem;
	}

	.line {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
</style>
