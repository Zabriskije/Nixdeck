<!-- Addresses to open after a name. Pills, past two the first and the rest in a menu; or links in a
     line of text. Where the name before them would be cut (data-tight, set by what holds them), one
     icon stands for all, or, still cut (data-tight="ports"), those with no such icon go. They open
     in a new tab, unless the settings say otherwise. -->
<script lang="ts" module>
	export type Pill = {
		key: string | number;
		/** Without one it shows as the icon. */
		label?: string;
		/** Without one it is only named. */
		href?: string;
		/** Its tooltip. */
		tip: string;
	};
</script>

<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import { shown as settings } from '#lib/shown.svelte.ts';
	import Menu from './Menu.svelte';
	import MenuItem from './MenuItem.svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		pills,
		icon,
		more,
		all,
		text = false
	}: {
		pills: Pill[];
		/** Before each in the menu, and for a pill with no label. */
		icon: IconComponent;
		/** Names the menu's button. */
		more: string;
		/** Names the icon that stands for them all where there is no room, when one may. */
		all?: string;
		text?: boolean;
	} = $props();

	// Past two pills, the first and the rest in a menu; a line of text has them all.
	const folded = $derived(!text && pills.length > 2);
	const shown = $derived(folded ? pills.slice(0, 1) : pills);
	const rest = $derived(folded ? pills.slice(1) : []);
	const newTab = $derived(settings.state.newTab);
</script>

<!-- No space around: a line of text puts its own. -->
{#snippet glyph()}{const Icon = $derived(icon)}<span class="glyph"><Icon /></span>{/snippet}
{#snippet pill(p: Pill, bare = !p.label)}{#if p.href}<Tooltip text={p.tip}>
			<a
				class={text ? 'text-action' : 'pill pill-text pill-action'}
				href={p.href}
				target={newTab ? '_blank' : undefined}
				rel="noopener noreferrer"
				aria-label={bare ? (p.label ?? p.tip) : undefined}
			>
				{#if bare}{@render glyph()}{:else}{p.label}{/if}
			</a>
		</Tooltip>{:else}<span class={text ? undefined : 'pill pill-text'}>
			{p.label}
		</span>{/if}{/snippet}

{#if pills.length}
	<span class={['pills', { text, whole: all, spare: !all && !text }]}>
		{#each shown as p, i (p.key)}{text && i ? ', ' : ''}{@render pill(p)}{/each}
		{#if rest.length}
			<Menu pill label={more} tip={more}>
				{#snippet trigger()}+{rest.length}{/snippet}
				{#each rest as p (p.key)}
					<MenuItem {icon} href={p.href} external={newTab} disabled={!p.href}>
						{p.label ?? p.tip}
					</MenuItem>
				{/each}
			</Menu>
		{/if}
	</span>
	{#if all}
		<span class="pills tight">
			{#if pills.length === 1}
				{@render pill(pills[0], true)}
			{:else}
				<Menu pill label={all} tip={all}>
					{#snippet trigger()}{@render glyph()}{/snippet}
					{#each pills as p (p.key)}
						<MenuItem {icon} href={p.href} external={newTab} disabled={!p.href}>
							{p.label ?? p.tip}
						</MenuItem>
					{/each}
				</Menu>
			{/if}
		</span>
	{/if}
{/if}

<style>
	.pills {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		gap: var(--space-1);
		font-family: var(--font-sans);

		/* A line of text: its commas and spaces are its gaps. */
		&.text {
			display: inline;
		}
		&.tight {
			display: none;
		}
	}

	:global([data-tight]) {
		.whole {
			display: none;
		}
		.tight {
			display: inline-flex;
		}
	}

	:global([data-tight='ports']) .spare {
		display: none;
	}

	/* As tall as a line of words. */
	.glyph {
		display: inline-flex;
		align-items: center;
		vertical-align: top;
		height: 1lh;
	}
</style>
