<!-- The toasts, at the top of the page, over everything: each with its icon, its text and a close. -->
<script lang="ts">
	import { WarnIcon, CloseIcon } from '#lib/icons.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import Button from './Button.svelte';
	import CodeText from './CodeText.svelte';

	let box = $state<HTMLElement>();

	$effect(() => {
		if (!box) return;
		const open = box.matches(':popover-open');
		if (toasts.shown.length && !open) box.showPopover();
		else if (!toasts.shown.length && open) box.hidePopover();
	});
</script>

<div bind:this={box} class="toasts" popover="manual">
	<!-- The newest on top. -->
	{#each toasts.shown.toReversed() as toast (toast.key)}
		{const Icon = $derived(toast.icon ?? WarnIcon)}
		<div class="popover toast" role={toast.kind === 'error' ? 'alert' : 'status'}>
			<span class="icon-line {toast.kind}"><Icon /></span>
			<span class="text">
				<CodeText text={toast.text} />
				{#if toast.link}<a href={toast.link.href} onclick={() => toasts.close(toast.key)}>
						{toast.link.text}
					</a>{/if}
			</span>
			<Button
				variant="ghost"
				size="small-square"
				class="close"
				aria-label="Close"
				onclick={() => toasts.close(toast.key)}
			>
				<CloseIcon />
			</Button>
		</div>
	{/each}
</div>

<style>
	/* Across the page, 0.5rem off its edges: the toasts narrow with it. Clicks pass between them. */
	.toasts {
		inset: var(--space-2) var(--space-2) auto;
		width: auto;
		max-height: calc(100dvh - var(--space-4));
		margin: 0;
		padding: 0;
		border: 0;
		background: none;
		overflow: auto;
		pointer-events: none;
		flex-direction: column;
		align-items: center;
		gap: var(--space-2);

		&:popover-open {
			display: flex;
		}
	}

	.toast {
		display: flex;
		align-items: start;
		gap: var(--space-2);
		flex-shrink: 0;
		width: max-content;
		max-width: min(var(--width-3xl), 100%);
		pointer-events: auto;
		padding: var(--space-3) var(--space-1) var(--space-3) var(--space-3);
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
	}

	/* On the first line, whatever the text's length. */
	.icon-line {
		display: flex;
		align-items: center;
		height: 1lh;
		font-size: var(--icon-size);

		&.error {
			color: var(--color-crit);
		}
		&.warn {
			color: var(--color-warn);
		}
	}

	.text {
		font-variant-numeric: normal;
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}

	/* Its square kept, on the first line: past the toast's padding above and below. */
	.toast :global(.close) {
		margin-block: calc(-1 * var(--space-2));
		color: var(--color-muted);
	}
</style>
