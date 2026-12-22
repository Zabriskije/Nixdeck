<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import { page } from '$app/state';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
	import { AccountIcon, ImagesIcon, AlertsIcons, type IconComponent } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import { toasts } from '#lib/toasts.svelte.ts';

	let { children }: { children: Snippet } = $props();

	/** problems: the states whose toasts are about the section, shown again when it opens. */
	const sections: {
		href: string;
		title: string;
		icon: IconComponent;
		problems?: string[];
	}[] = [
		{ href: '/settings/account', title: 'Account', icon: AccountIcon },
		{ href: '/settings/images', title: 'Images', icon: ImagesIcon, problems: ['settings'] },
		{
			href: '/settings/alerts',
			title: 'Alerts',
			icon: AlertsIcons,
			problems: ['settings', 'channels']
		}
	];
	const current = $derived(sections.find((s) => s.href === page.url.pathname));

	$effect(() => {
		const problems = current?.problems ?? [];
		untrack(() => problems.forEach((state) => toasts.remind(state)));
	});
</script>

{#snippet line(href: string)}
	{const section = $derived(sections.find((s) => s.href === href))}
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
		<Card sections>
			<CardHead title={current?.title ?? 'Settings'} />
			<hr />
			{@render children()}
		</Card>
	</SideNav>
</main>
