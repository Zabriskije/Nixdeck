<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { files } from '#lib/files.svelte.ts';
	import { HomeIcon, SettingsIcon, StackIcon } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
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

	let logo = $state<HTMLElement>();

	/** As the bar narrows, its name stays whole as long as it can: the theme goes first, then the
	 * stack, and only then the name ends in an ellipsis. Settings stays. */
	function fit() {
		if (!bar || !logo) return;
		// Measured in fractions of a pixel: the ellipsis shows before the rounded widths differ.
		const text = document.createRange();
		text.selectNodeContents(logo);
		for (const hide of ['0', '1', '2']) {
			bar.dataset.hide = hide;
			const s = getComputedStyle(logo);
			const room =
				logo.getBoundingClientRect().width - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
			if (text.getBoundingClientRect().width <= room) return;
		}
	}

	$effect(() => {
		if (!bar) return;
		void files.paths;
		fit();
		const resized = new ResizeObserver(fit);
		resized.observe(bar);
		document.fonts.ready.then(fit);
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
		<span class="stack"
			><Tooltip text="Stack">
				<Button href="/stack" variant="ghost" size="square" aria-label="Stack">
					<span class="glyph"><StackIcon /></span>
				</Button>
			</Tooltip></span
		>
	{/if}
	<Tooltip text="Settings">
		<Button href="/settings" variant="ghost" size="square" aria-label="Settings">
			<span class="glyph"><SettingsIcon /></span>
		</Button>
	</Tooltip>
{/snippet}

<header class="navbar" bind:this={bar}>
	<Tooltip whole={meta.name}>
		<a href="/" class="logo ellipsis" aria-label="Home" bind:this={logo}>{meta.name}</a>
	</Tooltip>
	<div class="end">{@render actions()}</div>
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
		height: var(--space-16);
		margin: var(--space-4) 0;
		padding: 0 var(--card-padding);
		border: 1px solid var(--color-divider);
		border-radius: var(--radius-md);
		background: var(--color-card);
	}

	.logo {
		margin-inline-end: var(--space-3);
		padding: var(--space-2) var(--space-2) var(--space-2) 0;
		color: var(--color-text);
		font-size: var(--text-xl);
		font-weight: 700;
		letter-spacing: -0.03em;
		text-decoration: none;
	}

	.end {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		margin-inline-start: auto;
	}

	.glyph {
		display: inline-flex;
		font-size: var(--icon-size-nav);
	}

	.theme,
	.stack {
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
	:global(.navbar[data-hide='2']) .stack {
		display: none;
	}
</style>
