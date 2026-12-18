<!-- Asks before an action that cannot be undone. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import CodeText from '#lib/components/CodeText.svelte';

	let {
		open = $bindable(),
		title,
		text,
		action,
		onconfirm
	}: {
		open: boolean;
		title: string;
		text: string;
		/** The confirming button's label. */
		action: string;
		onconfirm: () => void;
	} = $props();

	const id = $props.id();
	let dialog = $state<HTMLDialogElement>();
	// Focused itself, so no button shows a focus ring when it opens: Chromium leaves autofocus on
	// the dialog unheeded and focuses its first button.
	$effect(() => {
		if (!open) return dialog?.close();
		dialog?.showModal();
		dialog?.focus();
	});

	function confirm() {
		open = false;
		onconfirm();
	}
</script>

<dialog bind:this={dialog} onclose={() => (open = false)} aria-labelledby={id} tabindex="-1">
	<h2 {id}><CodeText text={title} /></h2>
	<p><CodeText {text} /></p>
	<div class="buttons">
		<Button variant="outline" onclick={() => (open = false)} label="Cancel" />
		<Button variant="primary" onclick={confirm} label={action} />
	</div>
</dialog>

<style>
	/* Centered above the window's bottom fifth, so a little above the middle, and never past its
	   room there: what does not fit scrolls. */
	dialog {
		inset-block: 1rem calc(20dvh + 1rem);
		max-height: calc(100dvh - 20dvh - 2rem);
		width: min(24rem, calc(100vw - 2rem));
		padding: var(--card-padding);
		border: 1px solid var(--color-border);
		border-radius: var(--radius);
		background: var(--color-popover);
		color: var(--color-text);
		box-shadow: var(--shadow-lg);

		/* Holds the focus only until Tab moves it to a button. */
		&:focus {
			outline: none;
		}

		&::backdrop {
			background: oklch(0% 0 0 / 0.5);
		}
	}

	h2 {
		font-size: 1.125rem;
		font-weight: 600;
	}

	p {
		margin-top: 0.5rem;
		color: var(--color-muted);
		font-size: 0.875rem;
	}

	.buttons {
		display: flex;
		justify-content: end;
		gap: 0.5rem;
		margin-top: 1.5rem;
	}
</style>
