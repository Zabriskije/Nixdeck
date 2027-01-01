<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { files } from '#lib/files.svelte.ts';
	import { HomeIcon, SettingsIcon, StackEditorIcon } from '#lib/icons.ts';
	import { ms } from '#lib/motion.ts';
	import { fly } from 'svelte/transition';

	files.load();

	let bar = $state<HTMLElement>();
	/** The bar has scrolled out of view. */
	let away = $state(false);
	/** The last scroll went up. */
	let up = $state(false);
	let lastY = 0;

	$effect(() => {
		if (!bar) return;
		const seen = new IntersectionObserver(([entry]) => (away = !entry.isIntersecting));
		seen.observe(bar);
		return () => seen.disconnect();
	});

	let end = $state<HTMLElement>();

	/** As the bar narrows, the theme goes first, then the stacks. The logo and the settings stay. */
	function fit() {
		if (!bar || !end) return;
		for (const hide of ['0', '1', '2']) {
			bar.dataset.hide = hide;
			const edge =
				bar.getBoundingClientRect().right - parseFloat(getComputedStyle(bar).paddingRight);
			if (end.getBoundingClientRect().right <= edge) return;
		}
	}

	$effect(() => {
		if (!bar) return;
		void files.paths;
		fit();
		const resized = new ResizeObserver(fit);
		resized.observe(bar);
		return () => resized.disconnect();
	});

	function scrolled() {
		const y = window.scrollY;
		// A few pixels either way are a hand's tremble, not a direction.
		if (Math.abs(y - lastY) < 4) return;
		up = y < lastY;
		lastY = y;
	}
</script>

<svelte:window onscroll={scrolled} />

{#snippet actions()}
	<span class="theme"><ThemeButton /></span>
	{#if files.paths}
		<span class="stacks">
			<Tooltip text="Stack editor">
				<Button href="/stacks" variant="ghost" size="square" aria-label="Stack editor">
					<span class="glyph"><StackEditorIcon /></span>
				</Button>
			</Tooltip>
		</span>
	{/if}
	<Tooltip text="Settings">
		<Button href="/settings" variant="ghost" size="square" aria-label="Settings">
			<span class="glyph"><SettingsIcon /></span>
		</Button>
	</Tooltip>
{/snippet}

<header class="navbar" bind:this={bar}>
	<a href="/" class="logo" aria-label="Home"><Logo /></a>
	<div class="end" bind:this={end}>{@render actions()}</div>
</header>

<!-- Back in reach once the bar is gone, as soon as the page scrolls up. -->
{#if away && up}
	<nav
		class="floating pill"
		aria-label="Actions"
		transition:fly={{ y: -8, duration: ms('--duration-default') }}
	>
		<Tooltip text="Home">
			<Button href="/" variant="ghost" size="square" aria-label="Home">
				<span class="glyph"><HomeIcon /></span>
			</Button>
		</Tooltip>
		{@render actions()}
	</nav>
{/if}

<style>
	.navbar {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		height: var(--space-16);
		padding: 0 var(--card-padding);
		border: 1px solid var(--color-divider);
		border-radius: var(--radius-md);
		background: var(--color-card);
	}

	.logo {
		flex-shrink: 0;
		color: var(--color-text);
	}

	.end {
		display: flex;
		flex-shrink: 0;
		align-items: center;
		gap: var(--space-2);
		margin-inline-start: auto;
	}

	.glyph {
		display: inline-flex;
		font-size: var(--icon-size-nav);
	}

	.theme,
	.stacks {
		display: contents;
	}

	.floating {
		position: fixed;
		top: var(--space-4);
		left: 50%;
		translate: -50%;
		z-index: 10;
		display: flex;
		align-items: center;
		gap: var(--space-1);
		padding: var(--space-1);
		box-shadow: var(--shadow-md);
		--button-radius: var(--radius-full);
	}

	:global(.navbar:is([data-hide='1'], [data-hide='2'])) .theme,
	:global(.navbar[data-hide='2']) .stacks {
		display: none;
	}
</style>
