<!-- A page's title card: the name, with what goes before and after it, and a row of facts. -->
<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import { WarnIcon, InfoIcon, NoticeIcon, type IconComponent } from '#lib/icons.ts';
	import Card from './Card.svelte';
	import CodeText from './CodeText.svelte';
	import Tooltip from './Tooltip.svelte';
	import { pendingText, type Pending } from '#lib/pending.ts';
	import type { CardNotice } from '#lib/reasons.ts';

	/** tone colors the icon: good for done, warn for waiting on the user. */
	export type Fact = {
		icon: IconComponent;
		value: string;
		label?: string;
		tone?: 'good' | 'warn';
		/** Makes the fact a button. */
		onclick?: () => void;
		/** Shown in place of the value, which still says it to a screen reader: what does
		 *  something itself (links). Only the icon has the tooltip then. */
		body?: Snippet;
	};

	const noticeIcons = { warn: WarnIcon, file: NoticeIcon, info: InfoIcon };

	let {
		title,
		facts,
		notices = [],
		lead,
		after,
		end,
		wrap = false,
		level = 1,
		pending
	}: {
		title: string;
		facts: Fact[];
		/** Each whole on its lines under the facts, in this order (names between backticks show as
		 *  code); an undefined one is left out. */
		notices?: (CardNotice | undefined)[];
		/** Before the title, on its line. */
		lead?: Snippet;
		/** After the title, on its line. */
		after?: Snippet;
		/** At the end of the card, beside the title and the facts. */
		end?: Snippet;
		/** The end goes below the title when it no longer fits beside it. Without it, the end folds into
		 *  its menu instead (`UnitActions` with fold). */
		wrap?: boolean;
		/** The title's heading: 2 for a card under the page's own. */
		level?: 1 | 2;
		/** Marks the title with a change not applied yet. */
		pending?: Pending;
	} = $props();

	const shown = $derived(notices.filter((n) => n !== undefined));

	let main = $state<HTMLElement>();
	let heading = $state<HTMLElement>();
	let endBox = $state<HTMLElement>();
	let folded = $state(false);
	// The end's width with its buttons out, read while they are.
	let wide = 0;

	/** Folds the end when the title line, the gap and the end's buttons no longer fit side by side:
	 *  the facts under the title take what is left. Past the menu (or, with wrap, on a line of its
	 *  own) the card is tight: what goes after the title narrows (`Pills`), then the title is cut. */
	function fit() {
		const card = main?.parentElement;
		if (!card || !heading || !endBox) return;
		// Measured with all of it out.
		card.removeAttribute('data-tight');
		const end = endBox.getBoundingClientRect().width;
		if (!folded) wide = end;
		const line = document.createRange();
		line.selectNodeContents(heading);
		// The title's whole text, where its box may be cut.
		const name = heading.querySelector('.ellipsis')!;
		const text = document.createRange();
		text.selectNodeContents(name);
		const need =
			line.getBoundingClientRect().width -
			name.getBoundingClientRect().width +
			text.getBoundingClientRect().width;
		const s = getComputedStyle(card);
		const room =
			card.getBoundingClientRect().width -
			(['paddingLeft', 'paddingRight', 'borderLeftWidth', 'borderRightWidth'] as const).reduce(
				(sum, k) => sum + parseFloat(s[k]),
				0
			);
		const gap = parseFloat(s.columnGap);
		card.toggleAttribute(
			'data-tight',
			need + (wrap ? 0 : gap + end) > room + 0.01 && (wrap || folded)
		);
		if (!wrap) folded = need + gap + wide > room + 0.01;
	}

	$effect(() => {
		if (!main || !endBox) return;
		const card = main.parentElement!;
		untrack(fit);
		const resized = new ResizeObserver(fit);
		resized.observe(card);
		resized.observe(heading!);
		// Narrower when what is after it grows.
		resized.observe(heading!.querySelector('.title')!);
		document.fonts.ready.then(fit);
		return () => resized.disconnect();
	});
</script>

<Card class="info-card {wrap ? 'wrap' : ''} {folded ? 'folded' : ''}">
	<div class="main" bind:this={main}>
		<svelte:element this={`h${level}`} class="heading card-title" bind:this={heading}>
			{#if lead}{@render lead()}{/if}<span class="title">
				<Tooltip whole={title} text={pending && pendingText(pending)}>
					<span class="trim-text-x ellipsis {pending ? `pending-${pending}` : ''}">{title}</span>
				</Tooltip>
			</span>{#if pending}<span class="sr-only">
					{pendingText(pending)}
				</span>{/if}{#if after}{@render after()}{/if}
		</svelte:element>
		<div class="details">
			<div class="row">
				{#each facts as fact (fact.icon)}
					<span class="fact {fact.tone ?? ''}">
						<span class="separator"></span>{#if fact.body}<span class="body">
								<Tooltip text={fact.label}>
									<span class="fact-icon" role="img" aria-label={fact.label ?? fact.value}>
										<fact.icon />
									</span>
								</Tooltip><span class="content">{@render fact.body()}</span>
							</span>{:else}<Tooltip
								text={fact.label}
								whole={fact.label ? `${fact.label}: ${fact.value}` : fact.value}
							>
								{#if fact.onclick}<button
										type="button"
										class="body text-action"
										onclick={fact.onclick}
									>
										<fact.icon /><span class="ellipsis">{fact.value}</span>
									</button>{:else}<span class="body">
										<fact.icon /><span class="ellipsis">{fact.value}</span>
									</span>{/if}
							</Tooltip>{/if}
					</span>
				{/each}
			</div>
			{#if shown.length}<div class="notices">
					{#each shown as notice (notice.text)}
						{const Icon = $derived(noticeIcons[notice.tone])}
						<p class="notice {notice.tone}"><Icon /><span><CodeText text={notice.text} /></span></p>
					{/each}
				</div>{/if}
		</div>
	</div>
	{#if end}
		<div class="end" bind:this={endBox}>{@render end()}</div>
	{/if}
</Card>

<style>
	/* What it holds side by side, not one under the other. */
	:global(.info-card) {
		display: flex;
		flex-direction: row;
		align-items: center;
		gap: var(--space-4) var(--space-8);
	}

	/* The facts and the notice take what is there and add nothing to it: the title line alone
	   says how wide the card's start wants to be. */
	.row,
	.notices {
		contain: inline-size;
	}

	/* The title line, then its facts and notices. */
	.main {
		display: flex;
		flex-direction: column;
		gap: var(--space-4);
		flex: 1 1 0;
		min-width: 0;
		margin-inline-end: auto;
		/* Hides the separator of each line's first fact, which the row pulls past this edge. */
		overflow-x: clip;
	}

	/* Its buttons out, or folded into the menu when they no longer fit beside the title line. */
	.end {
		flex: 0 0 auto;
	}

	:global(.info-card.folded) .end {
		/* The menu's button. */
		width: var(--control-height-sm);
	}

	:global(.info-card.wrap) {
		flex-wrap: wrap;

		/* As wide as its title line wants, so the end goes below only when the title would be cut. */
		.main {
			flex-basis: auto;
		}

		/* Beside the title while it fits, else on a line of its own, where it may still narrow. */
		.end {
			flex-shrink: 1;
			min-width: 0;
		}
	}

	.heading {
		--mark-dot: var(--space-2-5);
		--mark-icon: var(--icon-size);
		--mark-text: var(--text-sm);
		--mark-gap: var(--space-2-5);

		display: flex;
		align-items: center;
		gap: var(--mark-gap);
		/* The title ends at its small letters, so what sits beside it centers on them: this gives
		   its capitals their room back, where they were. */
		padding-top: calc(1cap - 1ex);
		/* A line's height, for what sits beside the name. */
		line-height: var(--leading-2xl);

		/* Only the name gives way; what sits beside it, taller than its trimmed letters (a button
		   too), does not make the line taller or move it: centered, it stays on the name whatever
		   its margins. A tooltip's bubble is in the top layer, not on the line. */
		& > :global(:not(.title, [popover])) {
			flex-shrink: 0;
			margin-block: calc(-1 * var(--space-6));
		}

		.title {
			display: flex;
			min-width: 0;
		}
	}

	.details {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
	}

	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		/* Its text is not trimmed, so the icons center on the whole line: below, the card keeps
		   the room it had with the text trimmed. */
		margin-bottom: calc(-1 * (1lh - var(--space-4)) / 2);
		margin-inline-start: calc(-1 * var(--space-3) - var(--space-px));
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		color: var(--color-muted);
		white-space: nowrap;
	}

	/* Its separator as far from it as from the fact before. */
	.fact {
		display: flex;
		min-width: 0;
		align-items: center;
		gap: var(--space-3);

		/* What the tooltip is over: the separator stays outside. */
		.body {
			display: flex;
			min-width: 0;
			align-items: center;
			gap: var(--space-1-5);
		}

		:global(.icon) {
			font-size: var(--icon-size);
		}

		.fact-icon {
			display: inline-flex;
		}

		.content {
			display: inline-flex;
			min-width: 0;
		}

		&.good :global(.icon) {
			color: var(--color-good);
		}
		&.warn :global(.icon) {
			color: var(--color-warn);
		}
	}

	.notices {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}

	.notice {
		display: flex;
		gap: var(--space-1-5);
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		color: var(--color-muted);

		/* As tall as a line, so it centers on the first. */
		:global(.icon) {
			flex-shrink: 0;
			height: 1lh;
			font-size: var(--icon-size);
			color: var(--color-warn);
		}
		&.info :global(.icon) {
			color: var(--color-muted);
		}
	}
</style>
