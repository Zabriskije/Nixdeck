<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { DarkThemeIcon, LightThemeIcon, SystemThemeIcon } from '#lib/icons.ts';
	import { theme } from '#lib/theme.svelte.ts';

	const ThemeIcon = $derived(
		{ light: LightThemeIcon, dark: DarkThemeIcon, system: SystemThemeIcon }[theme.current]
	);
</script>

<Tooltip text="Switch theme">
	<Button variant="ghost" size="square" aria-label="Switch theme" onclick={() => theme.next()}>
		{#key theme.current}
			<span class="theme-icon" class:system={theme.current === 'system'}><ThemeIcon /></span>
		{/key}
	</Button>
</Tooltip>

<style>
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
</style>
