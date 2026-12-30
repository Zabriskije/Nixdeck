<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import { page } from '$app/state';
	import Card from '#lib/components/Card.svelte';
	import CardHead from '#lib/components/CardHead.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
	import {
		AboutIcon,
		AccountIcon,
		ImagesIcon,
		LinkIcon,
		AlertsIcons,
		type IconComponent
	} from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import { session } from '#lib/session.svelte.ts';
	import { managedNote, settings } from '#lib/settings.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';

	let { children }: { children: Snippet } = $props();

	/** problems: the states whose toasts are about the section, shown again when it opens. */
	const sections: {
		href: string;
		title: string;
		icon: IconComponent;
		problems?: string[];
		/** All it holds is in the settings' file. */
		file?: boolean;
	}[] = [
		{
			href: '/settings/account',
			title: 'Account',
			icon: AccountIcon,
			// How long a sign-in lasts, with the app's own password.
			problems: session.password ? ['settings'] : []
		},
		{
			href: '/settings/images',
			title: 'Images',
			icon: ImagesIcon,
			problems: ['settings'],
			file: true
		},
		{
			href: '/settings/alerts',
			title: 'Alerts',
			icon: AlertsIcons,
			problems: ['settings', 'channels'],
			file: true
		},
		{
			href: '/settings/links',
			title: 'Links',
			icon: LinkIcon,
			problems: ['settings'],
			file: true
		},
		{
			href: '/settings/about',
			title: 'About',
			icon: AboutIcon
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
			<CardHead
				title={current?.title ?? 'Settings'}
				locked={current?.file && settings.managed ? managedNote : undefined}
			/>
			<hr />
			{@render children()}
		</Card>
	</SideNav>
</main>
