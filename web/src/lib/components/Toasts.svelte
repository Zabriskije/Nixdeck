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
		{@const Icon = toast.icon ?? WarnIcon}
		<div class="popover toast" role={toast.kind === 'error' ? 'alert' : 'status'}>
			<span class="icon-line {toast.kind}"><Icon /></span>
			<span class="text"
				><CodeText text={toast.text} />
				{#if toast.link}<a href={toast.link.href} onclick={() => toasts.close(toast.key)}
						>{toast.link.text}</a
					>{/if}</span
			>
			<Button
				variant="ghost"
				size="small-square"
				class="close"
				aria-label="Close"
				onclick={() => toasts.close(toast.key)}><CloseIcon /></Button
			>
		</div>
	{/each}
</div>

<style>
	/* Across the page, 0.5rem off its edges: the toasts narrow with it. Clicks pass between them. */
	.toasts {
		inset: 0.5rem 0.5rem auto;
		width: auto;
		max-height: calc(100dvh - 1rem);
		margin: 0;
		padding: 0;
		border: 0;
		background: none;
		overflow: auto;
		pointer-events: none;
		flex-direction: column;
		align-items: center;
		gap: 0.5rem;

		&:popover-open {
			display: flex;
		}
	}

	.toast {
		display: flex;
		align-items: start;
		gap: 0.5rem;
		flex-shrink: 0;
		width: max-content;
		max-width: min(50rem, 100%);
		pointer-events: auto;
		padding: 0.75rem 0.25rem 0.75rem 0.75rem;
		font-size: 0.875rem;
		line-height: 1.25rem;
	}

	/* On the first line, whatever the text's length. */
	.icon-line {
		display: flex;
		align-items: center;
		height: 1.25rem;
		font-size: 1rem;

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
		margin-block: -0.5rem;
		color: var(--color-muted);
	}
</style>
