<!-- A button that opens a list of choices below it and shows the one chosen. -->
<script lang="ts" generics="T extends string">
	import type { Snippet } from 'svelte';
	import { SelectedIcon } from '#lib/icons.ts';
	import Caret from './Caret.svelte';

	type Props = {
		value: T | null;
		/** Each choice's value and label, and whether it may not be picked. */
		options: [T, string, boolean?][];
		id?: string;
		/** The id of what names it. */
		labelledby?: string;
		disabled?: boolean;
		onchange?: (value: T) => void;
		/** Draws a choice, in the list and as the one chosen, in place of its label. */
		option?: Snippet<[T]>;
		/** As wide as its longest label, not as its place. */
		fit?: boolean;
	};
	let {
		value = $bindable(),
		options,
		id,
		labelledby,
		disabled = false,
		onchange,
		option,
		fit = false
	}: Props = $props();

	const uid = $props.id();
	let trigger = $state<HTMLButtonElement>();
	let list = $state<HTMLDivElement>();
	let open = $state(false);

	const label = $derived(options.find(([v]) => v === value)?.[1] ?? '');

	function items() {
		return [...(list?.querySelectorAll<HTMLButtonElement>('[role="option"]:not(:disabled)') ?? [])];
	}

	function ontoggle(e: ToggleEvent) {
		open = e.newState === 'open';
		if (open) (items().find((b) => b.ariaSelected === 'true') ?? items()[0])?.focus();
	}

	function pick(v: T) {
		list?.hidePopover();
		trigger?.focus();
		if (v === value) return;
		value = v;
		onchange?.(v);
	}

	/** Arrows, Home and End move between the choices. */
	function onkeydown(e: KeyboardEvent) {
		const all = items();
		const at = all.indexOf(document.activeElement as HTMLButtonElement);
		const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: all.length - 1 }[e.key];
		if (to === undefined) return;
		e.preventDefault();
		all[Math.max(0, Math.min(all.length - 1, to))]?.focus();
	}
</script>

<button
	bind:this={trigger}
	type="button"
	class="trigger"
	class:fit
	{id}
	{disabled}
	aria-labelledby={labelledby}
	aria-haspopup="listbox"
	aria-expanded={open}
	popovertarget="select-{uid}"
	style:anchor-name="--select-{uid}"
>
	{#if option && value !== null}<span class="option">{@render option(value)}</span>{:else if fit}
		<!-- Every label in one place, only the chosen one seen: the widest sets the width. -->
		<span class="labels"
			>{#each options as [v, text] (v)}<span aria-hidden={v !== value} class:hidden={v !== value}
					>{text}</span
				>{/each}{#if value === null}<span>{label}</span>{/if}</span
		>
	{:else}<span class="ellipsis">{label}</span>{/if}
	<Caret />
</button>
<div
	bind:this={list}
	class="list popover"
	id="select-{uid}"
	popover="auto"
	role="listbox"
	aria-labelledby={labelledby}
	tabindex="-1"
	style:position-anchor="--select-{uid}"
	{ontoggle}
	{onkeydown}
>
	{#each options as [v, text, off] (v)}
		<button
			type="button"
			class="item popover-item"
			role="option"
			disabled={off}
			aria-selected={v === value}
			onclick={() => pick(v)}
		>
			{#if option}<span class="option">{@render option(v)}</span>{:else}{text}{/if}
			<span class="check"
				>{#if v === value}<SelectedIcon />{/if}</span
			>
		</button>
	{/each}
</div>

<style>
	.trigger {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		width: 100%;
		height: var(--control-height);
		padding: var(--space-2) var(--space-3);
		border: 1px solid var(--color-border);
		border-radius: var(--radius-md);
		background: var(--color-bg);
		color: var(--color-text);
		font-size: var(--text-sm);
		text-align: start;

		&:focus-visible {
			outline: 2px solid var(--color-ring);
			outline-offset: 2px;
		}
		&:disabled {
			cursor: default;
			opacity: 0.5;
		}
		&.fit {
			width: max-content;
			max-width: 100%;
		}
		:global(.icon) {
			flex: none;
			font-size: var(--icon-size);
		}
		:global(.caret) {
			color: var(--color-muted);
		}
	}

	.labels {
		display: grid;
		min-width: 0;
		/* An item in the list keeps 0.25rem more around its text than the trigger (the list's
		   padding and --item-inset, against the trigger's padding), so its longest fits on a line. */
		padding-inline-end: var(--space-1);

		> * {
			grid-area: 1 / 1;
			white-space: nowrap;
		}
		.hidden {
			visibility: hidden;
		}
	}

	.list {
		inset: auto;
		top: anchor(bottom);
		left: anchor(left);
		width: anchor-size(width);
		margin-top: var(--space-1);
		position-try-fallbacks: flip-block;
	}

	.item {
		gap: var(--space-2);
		padding: var(--space-1-5) var(--item-inset);
		font-size: var(--text-sm);
	}

	.option {
		display: flex;
		flex: 1;
		align-items: center;
		gap: var(--space-2);
		min-width: 0;
	}

	/* Kept by every option, so the list is as wide whichever is chosen. */
	.check {
		display: inline-flex;
		width: 1rem;
		margin-inline-start: auto;

		:global(.icon) {
			font-size: var(--icon-size);
		}
	}
</style>
