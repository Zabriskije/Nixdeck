<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { AddIcon, SettingsIcon } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
</script>

<header class="navbar">
	<a href="/" class="logo" aria-label="Home">{meta.name}</a>
	<div class="end">
		<ThemeButton />
		<Tooltip text="Settings">
			<Button href="/settings" variant="ghost" size="square" aria-label="Settings">
				<span class="settings"><SettingsIcon /></span>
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

	.end {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-inline-start: auto;
	}

	.settings {
		display: inline-flex;
		font-size: 1.2rem;
	}

	.navbar :global(.add .icon) {
		margin-inline-start: -0.25rem;
		font-size: 1rem;
	}
</style>
