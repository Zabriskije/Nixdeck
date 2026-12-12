<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import {
		AddIcon,
		DarkThemeIcon,
		LightThemeIcon,
		SearchIcon,
		SystemThemeIcon
	} from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import { theme } from '#lib/theme.svelte.ts';
	import { focusFilter } from './filter.ts';

	const isMac = navigator.platform.toUpperCase().includes('MAC');
	const ThemeIcon = $derived(
		{ light: LightThemeIcon, dark: DarkThemeIcon, system: SystemThemeIcon }[theme.current]
	);

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'k' && (isMac ? e.metaKey : e.ctrlKey)) {
			e.preventDefault();
			focusFilter();
		}
	}
</script>

<svelte:window {onkeydown} />

<header class="navbar">
	<a href="/" class="logo" aria-label="Home">{meta.name}</a>
	<Button class="search" onclick={focusFilter}>
		<SearchIcon />
		Search
		<span class="keys"><kbd>{isMac ? '⌘' : 'Ctrl'}</kbd><kbd>K</kbd></span>
	</Button>

	<div class="end">
		<Tooltip text="Switch theme">
			<Button variant="ghost" size="square" aria-label="Switch theme" onclick={() => theme.next()}>
				{#key theme.current}
					<span class="theme-icon" class:system={theme.current === 'system'}><ThemeIcon /></span>
				{/key}
			</Button>
		</Tooltip>
		<Tooltip text="Coming soon">
			<Button class="add" disabled>
				<AddIcon />
				Add Container
			</Button>
		</Tooltip>
	</div>
</header>

<style>
	.navbar {
		display: flex;
		align-items: center;
		height: 4rem;
		margin: 1rem 0;
		padding: 0 0.75rem 0 1.5rem;
		border: 1px solid color-mix(in srgb, var(--color-border) 60%, transparent);
		border-radius: var(--radius-md);
		background: var(--color-card);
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

	.navbar :global(.search) {
		padding: 0 1rem;
		color: var(--color-muted);
		gap: 0;

		:global(.icon) {
			margin-inline-end: 0.375rem;
			font-size: 1rem;
		}
	}

	.keys {
		display: flex;
		gap: 0.25rem;
		margin-inline-start: 0.875rem;
	}

	kbd {
		display: inline-flex;
		align-items: center;
		height: 1.25rem;
		padding: 0 0.375rem;
		border: 1px solid var(--color-border);
		border-radius: 0.25rem;
		background: var(--color-muted-bg);
		color: var(--color-muted);
		font-family: var(--font-mono);
		font-size: 10px;
		font-weight: 500;
	}

	.end {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-inline-start: auto;
	}

	.theme-icon {
		display: inline-flex;
		font-size: 1.2rem;
		animation: spin-in 200ms ease-out;

		&.system {
			font-size: 1.35rem;
		}
	}

	@keyframes spin-in {
		from {
			opacity: 0;
			rotate: -30deg;
		}
	}

	.navbar :global(.add .icon) {
		margin-inline-start: -0.25rem;
		font-size: 1rem;
	}

	@media (width < 48rem) {
		.navbar :global(.search) {
			display: none;
		}
	}
</style>
