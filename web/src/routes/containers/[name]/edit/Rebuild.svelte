<!-- The rebuild started from this page, or one already running when it opened: its output as it
comes, and how it ended. -->
<script lang="ts">
	import type { Run } from '#lib/api.ts';
	import Card from '#lib/components/Card.svelte';
	import { RebuiltIcon } from '#lib/icons.ts';
	import { tick } from 'svelte';

	let { run = $bindable() }: { run: Run | null } = $props();

	type Line = { t: number; msg: string; c: string };
	let lines = $state<Line[]>([]);
	let box = $state<HTMLElement>();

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
		const add = (more: Line[]) => {
			const follow = !box || box.scrollHeight - box.scrollTop - box.clientHeight < 40;
			lines = [...lines, ...more];
			if (follow) tick().then(() => box?.scrollTo({ top: box.scrollHeight }));
		};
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
				<span class="hammer"><RebuiltIcon /></span>Rebuilding…
			{:else if run.state === 'succeeded'}
				Rebuilt
			{:else}
				Rebuild failed
			{/if}
		</p>
		<div class="lines" bind:this={box} role="log">
			{#each lines as line (line.c)}
				<div class="line">{line.msg}</div>
			{/each}
		</div>
	</Card>
{/if}

<style>
	:global(.rebuild) {
		padding: 1rem 1.5rem 1.25rem;
	}

	.state {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 0.75rem;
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
			transform-origin: 17% 83%;
			animation: strike 0.9s infinite;
		}
	}

	@keyframes strike {
		0%,
		100% {
			rotate: -45deg;
			animation-timing-function: ease-in;
		}
		40% {
			rotate: 0deg;
			animation-timing-function: ease-out;
		}
		50% {
			rotate: -8deg;
			animation-timing-function: ease-in;
		}
		58% {
			rotate: 0deg;
			animation-timing-function: ease-in-out;
		}
	}

	.lines {
		max-height: 24rem;
		overflow: auto;
		font-family: var(--font-mono);
		font-size: 0.8125rem;
		line-height: 1.6;
	}

	.line {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
</style>
