<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import { AccountIcon, type IconComponent } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';

	let { children }: { children: Snippet } = $props();

	const sections: { href: string; title: string; icon: IconComponent }[] = [
		{ href: '/settings/account', title: 'Account', icon: AccountIcon }
	];
</script>

<svelte:head><title>Settings · {meta.name}</title></svelte:head>

<Card class="settings-page">
	<header>
		<h2>Settings</h2>
		<p>Manage how you sign in.</p>
	</header>
	<hr />
	<div class="body">
		<nav>
			{#each sections as section (section.href)}
				<Button
					href={section.href}
					variant="ghost"
					class={page.url.pathname === section.href ? 'current' : ''}
				>
					<section.icon />
					{section.title}
				</Button>
			{/each}
		</nav>
		<div class="content">
			{@render children()}
		</div>
	</div>
</Card>

<style>
	:global(.settings-page) {
		min-height: 24rem;
		margin-bottom: 3.5rem;
		padding: 1.5rem 1.75rem 2rem;
	}

	h2 {
		margin-bottom: 0.25rem;
		font-size: 1.5rem;
		font-weight: 600;
		letter-spacing: -0.025em;
	}

	header p {
		color: var(--color-muted);
		font-size: 0.875rem;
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
		display: grid;
		align-content: start;
		gap: 0.25rem;
		min-width: 10rem;
		max-width: 13rem;

		:global(.button) {
			justify-content: start;
			gap: 0.75rem;
			transition-duration: 50ms;
		}
		:global(.button .icon) {
			font-size: 1rem;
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
