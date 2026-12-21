<!-- A modal dialog: asks before an action that cannot be undone, or for what an action needs:
     children are the fields, and the action waits until ready. An action that answers (submit) keeps it open until
     it says it went through. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import Button from '#lib/components/Button.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import Spinner from '#lib/components/Spinner.svelte';

	let {
		open = $bindable(),
		title,
		text,
		action,
		onconfirm,
		submit,
		children,
		extra,
		ready = true
	}: {
		open: boolean;
		title: string;
		text?: string;
		/** The confirming button's label. */
		action: string;
		/** Runs once the dialog closes. */
		onconfirm?: () => void;
		/** Runs in its place with the dialog open, its button busy: it closes on true. */
		submit?: () => Promise<boolean>;
		children?: Snippet;
		/** Buttons of its own, at the start of the row. */
		extra?: Snippet;
		/** The fields say what the action needs. */
		ready?: boolean;
	} = $props();

	const id = $props.id();
	let dialog = $state<HTMLDialogElement>();
	// Its first field focused, or the dialog itself, so no button shows a focus ring when it opens:
	// Chromium leaves autofocus on the dialog unheeded and focuses its first button.
	$effect(() => {
		if (!open) return dialog?.close();
		dialog?.showModal();
		(dialog?.querySelector('input') ?? dialog)?.focus();
	});

	// A click on the dimmed page around closes it, as Cancel: one that starts and ends there, so a
	// selection dragged out of a field does not.
	let pressedOutside = false;
	function outside(e: MouseEvent) {
		if (e.target !== dialog) return false;
		const r = dialog.getBoundingClientRect();
		return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
	}

	let busy = $state(false);

	async function confirm(e: SubmitEvent) {
		e.preventDefault();
		if (!ready || busy) return;
		if (!submit) {
			open = false;
			return onconfirm?.();
		}
		busy = true;
		if (await submit()) open = false;
		busy = false;
	}
</script>

<!-- Moved to the page's end: wherever it is asked from (a heading, a table's row), it takes none
     of that place's style, and its clicks do not reach it. -->
<dialog
	bind:this={dialog}
	{@attach (node) => {
		document.body.append(node);
		// Svelte removes it only where it was.
		return () => node.remove();
	}}
	onclose={() => (open = false)}
	onpointerdown={(e) => (pressedOutside = outside(e))}
	onclick={(e) => {
		if (pressedOutside && outside(e)) open = false;
	}}
	aria-labelledby={id}
	tabindex="-1"
>
	<form onsubmit={confirm}>
		<h2 {id}><CodeText text={title} /></h2>
		{#if text}<p><CodeText {text} /></p>{/if}
		{#if children}<div class="fields">{@render children()}</div>{/if}
		<div class="buttons">
			{#if extra}<span class="extra">{@render extra()}</span>{/if}
			<Button variant="outline" onclick={() => (open = false)} label="Cancel" />
			<Button variant="primary" type="submit" disabled={!ready || busy} label={action}>
				{#if busy}<Spinner />{/if}
			</Button>
		</div>
	</form>
</dialog>

<style>
	/* A little above the middle: its point at 40% of its height on the window's at 40%. As tall as
	   the window, it is 1rem from either edge, about; what does not fit then scrolls. */
	dialog {
		inset-block: 40% auto;
		translate: 0 -40%;
		max-height: calc(100dvh - var(--space-8));
		width: min(24rem, calc(100vw - 2rem));
		padding: var(--card-padding);
		border: 1px solid var(--color-border);
		border-radius: var(--radius);
		background: var(--color-popover);
		color: var(--color-text);
		box-shadow: var(--shadow-lg);
		/* A long name without spaces breaks rather than spill out. */
		overflow-wrap: anywhere;

		/* Holds the focus only until Tab moves it to a button. */
		&:focus {
			outline: none;
		}

		&::backdrop {
			background: oklch(0% 0 0 / 0.5);
		}
	}

	h2 {
		font-size: var(--text-lg);
		font-weight: 600;
	}

	p {
		margin-top: var(--space-2);
		color: var(--color-muted);
		font-size: var(--text-sm);
	}

	.fields {
		margin-top: var(--space-4);
	}

	.buttons {
		display: flex;
		justify-content: end;
		gap: var(--space-2);
		margin-top: var(--space-6);
	}

	.extra {
		display: flex;
		gap: var(--space-2);
		margin-inline-end: auto;
	}
</style>
