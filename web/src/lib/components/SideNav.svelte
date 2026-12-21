<!-- A list of pages in a card beside what the chosen one shows; on a narrow screen, a choice
     above it in place of the list. -->
<script lang="ts" generics="T extends string">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import Button from './Button.svelte';
	import Card from './Card.svelte';
	import Select from './Select.svelte';
	import Tools from './Tools.svelte';

	let {
		label,
		choice,
		items,
		current,
		line,
		head,
		tools,
		children
	}: {
		/** What the list holds, for a screen reader: "Files". */
		label: string;
		/** What the choice picks, for a screen reader: "File". */
		choice: string;
		items: { value: T; title: string; href: string }[];
		current: T | null;
		/** How an item reads, in the list and in the choice. */
		line: Snippet<[T]>;
		/** Above the list. */
		head?: Snippet;
		/** Beside the choice. */
		tools?: Snippet;
		/** What the chosen page shows. */
		children: Snippet;
	} = $props();

	const id = $props.id();
	let list = $state<HTMLElement>();
	// The chosen one in view in the list, a new one at its end too.
	$effect(() => {
		if (current) list?.querySelector(`[aria-current="page"]`)?.scrollIntoView({ block: 'nearest' });
	});

	const choices = $derived(items.map((i): [T, string] => [i.value, i.title]));

	function pick(value: T) {
		const item = items.find((i) => i.value === value);
		if (item) goto(item.href, { reset: false });
	}
</script>

<div class="side-nav">
	<Card class="side-list" padding="compact">
		{@render head?.()}
		<nav aria-label={label} bind:this={list}>
			{#each items as item (item.value)}
				<Button
					href={item.href}
					variant="ghost"
					class={item.value === current ? 'current' : ''}
					aria-current={item.value === current ? 'page' : undefined}
				>
					{@render line(item.value)}
				</Button>
			{/each}
		</nav>
	</Card>
	<Tools class="side-pick">
		<span id="{id}-choice" class="sr-only">{choice}</span>
		<div class="choose">
			<Select
				labelledby="{id}-choice"
				value={current}
				options={choices}
				option={line}
				onchange={pick}
			/>
		</div>
		{@render tools?.()}
	</Tools>
	{@render children()}
</div>

<style>
	.side-nav {
		display: grid;
		/* The list as wide as its longest item, up to a point. */
		grid-template-columns: fit-content(20rem) minmax(0, 1fr);
		gap: var(--space-4);
	}

	/* What goes above the list (a button) as wide as it wants; the list as wide as the card. */
	:global(.side-list) {
		align-self: start;
		align-items: start;
	}

	nav {
		display: grid;
		align-self: stretch;
		/* No wider than the list's column: a long item ends in an ellipsis. */
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-0-5);

		:global(.button) {
			min-width: 0;
			justify-content: start;
			gap: var(--space-2);
			transition-duration: var(--duration-fast);
		}
		:global(.current) {
			background: var(--color-muted-bg);
		}
	}

	/* Only narrow, in place of the list. */
	.side-nav :global(.side-pick) {
		display: none;
	}

	@media (width < 48rem) {
		.side-nav {
			display: flex;
			flex-direction: column;
		}
		.side-nav :global(.side-list) {
			display: none;
		}
		.side-nav :global(.side-pick) {
			display: flex;
		}

		.choose {
			flex: 1;
			min-width: 0;
		}
	}
</style>
