<!-- A page's title card: the name, with what goes before and after it, and a row of facts. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { InfoIcon, NoticeIcon, type IconComponent } from '#lib/icons.ts';
	import Card from './Card.svelte';
	import CodeText from './CodeText.svelte';
	import Tooltip from './Tooltip.svelte';

	/** tone colors the icon: good for done, warn for waiting on the user. */
	export type Fact = {
		icon: IconComponent;
		value: string;
		label?: string;
		tone?: 'good' | 'warn';
		/** Makes the fact a button. */
		onclick?: () => void;
	};

	let {
		title,
		facts,
		notice,
		href,
		lead,
		after,
		end,
		wrap = false,
		level = 1,
		noticeTone = 'warn'
	}: {
		title: string;
		/** Where the title leads, if anywhere. */
		href?: string;
		facts: Fact[];
		/** Something the user needs to fix, whole on a line under the facts (names between backticks show as code). */
		notice?: string;
		/** warn for something to fix; info for something only to know. */
		noticeTone?: 'warn' | 'info';
		/** Before the title, on its line. */
		lead?: Snippet;
		/** After the title, on its line. */
		after?: Snippet;
		/** At the end of the card, beside the title and the facts. */
		end?: Snippet;
		/** The end goes below the title when it no longer fits beside it, rather than squeezing. */
		wrap?: boolean;
		/** The title's heading: 2 for a card under the page's own. */
		level?: 1 | 2;
	} = $props();
</script>

<Card class="info-card {wrap ? 'wrap' : ''}">
	<div class="main">
		<svelte:element this={`h${level}`} class="heading">
			{#if lead}{@render lead()}{/if}<span class="title"
				><Tooltip whole={title}
					><span class="trim-text-x ellipsis"
						>{#if href}<a {href}>{title}</a>{:else}{title}{/if}</span
					></Tooltip
				></span
			>{#if after}{@render after()}{/if}
		</svelte:element>
		<div class="row">
			{#each facts as fact (fact.icon)}
				<span class="fact {fact.tone ?? ''}"
					><span class="separator"></span><Tooltip
						text={fact.label}
						whole={fact.label ? `${fact.label}: ${fact.value}` : fact.value}
						>{#if fact.onclick}<button type="button" class="body link" onclick={fact.onclick}
								><fact.icon /><span class="ellipsis">{fact.value}</span></button
							>{:else}<span class="body"
								><fact.icon /><span class="ellipsis">{fact.value}</span></span
							>{/if}</Tooltip
					></span
				>
			{/each}
		</div>
		{#if notice}<p class="notice {noticeTone}">
				{#if noticeTone === 'info'}<InfoIcon />{:else}<NoticeIcon />{/if}<span
					><CodeText text={notice} /></span
				>
			</p>{/if}
	</div>
	{#if end}
		{#if wrap}<div class="end">{@render end()}</div>{:else}{@render end()}{/if}
	{/if}
</Card>

<style>
	:global(.info-card) {
		display: flex;
		align-items: center;
		gap: 1rem;
		padding: var(--card-padding);
	}

	:global(.info-card.wrap) {
		flex-wrap: wrap;

		/* As wide as its title line wants, so the end goes below only when the title would be cut:
		   the facts and the notice take what is there and add nothing to it. */
		.main {
			flex-basis: auto;
			min-width: 0;
		}
		.row,
		.notice {
			contain: inline-size;
		}
	}

	/* Beside the title while it fits, else on a line of its own, where it may still narrow. */
	.end {
		min-width: 0;
	}

	.main {
		/* Room the name keeps before the end gives way, short of a menu's button beside it. */
		flex: 1 1 0;
		min-width: min(14rem, 100% - 3.25rem);
		margin-inline-end: auto;
		/* Hides the separator of each line's first fact, which the row pulls past this edge. */
		overflow-x: clip;
	}

	.heading {
		display: flex;
		align-items: center;
		gap: 0.625rem;
		/* The title ends at its small letters, so what sits beside it centers on them: this gives
		   its capitals their room back, where they were. */
		padding-top: calc(1cap - 1ex);
		margin-bottom: 1.125rem;
		font-size: 1.6rem;
		font-weight: 600;
		line-height: 2rem;

		/* Only the name gives way; what sits beside it, taller than its trimmed letters, does not
		   make the line taller or move it. */
		& > :global(:not(.title)) {
			flex-shrink: 0;
			margin-block: -0.5rem;
		}

		.title {
			display: flex;
			min-width: 0;
		}

		a {
			color: inherit;
			text-decoration: none;
		}
	}

	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		/* Its text is not trimmed, so the icons center on the whole line: below, the card keeps
		   the room it had with the text trimmed. */
		margin-bottom: calc((1rem - 1lh) / 2);
		margin-inline-start: calc(-0.75rem - 1px);
		font-size: 0.875rem;
		line-height: 1.25rem;
		color: var(--color-muted);
		white-space: nowrap;
	}

	.fact {
		display: flex;
		min-width: 0;
		align-items: center;
		gap: 0.375rem;

		/* With the fact's own gap after it, as wide as the row's. */
		.separator {
			margin-inline-end: 0.375rem;
		}

		/* What the tooltip is over: the separator stays outside. */
		.body {
			display: flex;
			min-width: 0;
			align-items: center;
			gap: 0.375rem;
		}

		:global(.icon) {
			font-size: 1rem;
		}

		.link {
			padding: 0;
			border: 0;
			background: none;
			color: inherit;
			font: inherit;
			cursor: pointer;

			&:hover {
				color: var(--color-text);
			}
			&:focus-visible {
				outline: 2px solid var(--color-ring);
				outline-offset: 2px;
				border-radius: var(--radius-sm);
			}
		}

		&.good :global(.icon) {
			color: var(--color-good);
		}
		&.warn :global(.icon) {
			color: var(--color-warn);
		}
	}

	.notice {
		display: flex;
		gap: 0.375rem;
		margin-top: 0.75rem;
		font-size: 0.875rem;
		line-height: 1.25rem;
		color: var(--color-muted);

		:global(.icon) {
			flex-shrink: 0;
			margin-top: 0.125rem;
			font-size: 1rem;
			color: var(--color-warn);
		}
		&.info :global(.icon) {
			color: var(--color-muted);
		}
	}
</style>
