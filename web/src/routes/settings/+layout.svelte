<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import { AccountIcon, ImagesIcon, type IconComponent } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';

	let { children }: { children: Snippet } = $props();

	const sections: { href: string; title: string; icon: IconComponent }[] = [
		{ href: '/settings/account', title: 'Account', icon: AccountIcon },
		{ href: '/settings/images', title: 'Images', icon: ImagesIcon }
	];
</script>

<svelte:head><title>Settings · {meta.name}</title></svelte:head>

<main class="page">
	<Card class="settings-page">
		<CardHead title="Settings" />
		<hr />
		<div class="body">
			<nav class="stack">
				{#each sections as section (section.href)}
					<Button
						href={section.href}
						variant="ghost"
						class={page.url.pathname === section.href ? 'current' : ''}
						label={section.title}
					>
						<section.icon />
					</Button>
				{/each}
			</nav>
			<div class="content">
				{@render children()}
			</div>
		</div>
	</Card>
</main>

<style>
	:global(.settings-page) {
		min-height: 24rem;
		padding: var(--card-padding);
	}

	hr {
		margin: 1.25rem 0;
	}

	.body {
		display: flex;
		gap: 3rem;
	}

	nav {
		position: sticky;
		top: 1.5rem;
		align-content: start;
		gap: 0.25rem;
		min-width: min(10rem, 100%);
		max-width: 13rem;

		:global(.button) {
			justify-content: start;
			gap: 0.75rem;
			transition-duration: var(--duration-fast);
		}
		:global(.current) {
			background: var(--color-muted-bg);
		}
	}

	.content {
		flex: 1;
		min-width: 0;
	}

	@media (width < 48rem) {
		.body {
			flex-direction: column;
			gap: 0.875rem;
		}
		nav {
			position: static;
			max-width: none;
		}
	}
</style>
