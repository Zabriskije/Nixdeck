<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
	import { AccountIcon, ImagesIcon, type IconComponent } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';

	let { children }: { children: Snippet } = $props();

	const sections: { href: string; title: string; icon: IconComponent }[] = [
		{ href: '/settings/account', title: 'Account', icon: AccountIcon },
		{ href: '/settings/images', title: 'Images', icon: ImagesIcon }
	];
	const current = $derived(sections.find((s) => s.href === page.url.pathname));
</script>

{#snippet line(href: string)}
	{@const section = sections.find((s) => s.href === href)}
	{#if section}<section.icon /><span>{section.title}</span>{/if}
{/snippet}

<svelte:head><title>{current?.title ?? 'Settings'} · {meta.name}</title></svelte:head>

<main class="page">
	<SideNav
		label="Settings"
		choice="Section"
		items={sections.map((s) => ({ value: s.href, title: s.title, href: s.href }))}
		current={current?.href ?? null}
		{line}
	>
		<Card class="settings-page">
			<CardHead title={current?.title ?? 'Settings'} flush />
			<hr />
			{@render children()}
		</Card>
	</SideNav>
</main>

<style>
	/* Its title, and each section of the page, apart by a line with as much room on either side,
	   held by the card alone: what is in it has no margin of its own. */
	:global(.settings-page) {
		display: flex;
		flex-direction: column;
		gap: 2rem;
		min-height: 24rem;
		padding: var(--card-padding);
	}

	/* A section's title, from its capitals, so the room above it is the line's. */
	:global(.settings-page > section > h4) {
		margin: 0 0 0.25rem;
		font-size: 1.125rem;
		font-weight: 500;
		text-box: trim-start cap alphabetic;
	}
</style>
