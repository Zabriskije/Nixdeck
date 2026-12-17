<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { files } from '#lib/files.svelte.ts';
	import { AddIcon, HomeIcon, SettingsIcon, StackIcon } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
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

	function scrolled() {
		const y = window.scrollY;
		// A few pixels either way are a hand's tremble, not a direction.
		if (Math.abs(y - lastY) < 4) return;
		up = y < lastY;
		lastY = y;
	}
</script>

<svelte:window onscroll={scrolled} />

{#snippet actions(compact: boolean)}
	<span class="theme"><ThemeButton /></span>
	{#if files.paths}
		<Tooltip text="Stack">
			<Button href="/stack" variant="ghost" size="square" aria-label="Stack">
				<span class="glyph"><StackIcon /></span>
			</Button>
		</Tooltip>
	{/if}
	<Tooltip text="Settings">
		<Button href="/settings" variant="ghost" size="square" aria-label="Settings">
			<span class="glyph"><SettingsIcon /></span>
		</Button>
	</Tooltip>
	<span class="add" class:compact>
		<Tooltip text="Coming soon">
			<Button
				disabled
				size={compact ? 'square' : 'default'}
				aria-label="Add Container"
				label={compact ? undefined : 'Add Container'}
			>
				<AddIcon />
			</Button>
		</Tooltip>
	</span>
{/snippet}

<header class="navbar" bind:this={bar}>
	<Tooltip whole={meta.name}>
		<a href="/" class="logo ellipsis" aria-label="Home">{meta.name}</a>
	</Tooltip>
	<div class="end">{@render actions(false)}</div>
</header>

<!-- Back in reach once the bar is gone, as soon as the page scrolls up. -->
{#if away && up}
	<nav class="floating pill" aria-label="Actions" transition:fly={{ y: -8, duration: 150 }}>
		<Tooltip text="Home">
			<Button href="/" variant="ghost" size="square" aria-label="Home">
				<span class="glyph"><HomeIcon /></span>
			</Button>
		</Tooltip>
		{@render actions(true)}
	</nav>
{/if}

<style>
	.navbar {
		display: flex;
		align-items: center;
		height: 4rem;
		margin: 1rem 0;
		padding: 0 var(--card-padding);
		border: 1px solid var(--color-divider);
		border-radius: var(--radius-md);
		background: var(--color-card);
		container: navbar / inline-size;
	}

	.logo {
		margin-inline-end: 0.75rem;
		padding: 0.5rem 0.5rem 0.5rem 0;
		color: var(--color-text);
		font-size: 1.3rem;
		font-weight: 700;
		letter-spacing: -0.03em;
		text-decoration: none;
	}

	.end {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-inline-start: auto;
	}

	.glyph {
		display: inline-flex;
		font-size: 1.2rem;
	}

	.theme,
	.add {
		display: contents;
	}

	.add :global(.icon) {
		font-size: 1rem;
	}

	.add:not(.compact) :global(.icon) {
		margin-inline-start: -0.25rem;
	}

	.floating {
		position: fixed;
		top: 1rem;
		left: 50%;
		translate: -50%;
		z-index: 10;
		display: flex;
		align-items: center;
		gap: 0.25rem;
		padding: 0.25rem;
		box-shadow: var(--shadow-md);
		--button-radius: var(--radius-full);
	}

	/* As the bar narrows: Add loses its label, then goes, then the theme; the name ends in an
	   ellipsis. */
	@container navbar (width < 24rem) {
		.add :global(.label) {
			display: none;
		}

		.add :global(.button) {
			width: var(--control-height);
			padding: 0;
		}

		.add:not(.compact) :global(.icon) {
			margin: 0;
		}
	}

	@container navbar (width < 16.5rem) {
		.add {
			display: none;
		}
	}

	@container navbar (width < 14rem) {
		.theme {
			display: none;
		}
	}
</style>
