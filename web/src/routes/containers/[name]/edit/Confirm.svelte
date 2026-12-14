<!-- Asks before an action that cannot be undone. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';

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
	$effect(() => {
		if (open) dialog?.showModal();
		else dialog?.close();
	});

	function confirm() {
		open = false;
		onconfirm();
	}
</script>

<dialog bind:this={dialog} onclose={() => (open = false)} aria-labelledby={id}>
	<h2 {id}>{title}</h2>
	<p>{text}</p>
	<div class="buttons">
		<Button variant="outline" onclick={() => (open = false)} label="Cancel" />
		<Button variant="primary" onclick={confirm} label={action} />
	</div>
</dialog>

<style>
	dialog {
		width: min(24rem, calc(100vw - 2rem));
		padding: var(--card-padding);
		border: 1px solid var(--color-border);
		border-radius: var(--radius);
		background: var(--color-popover);
		color: var(--color-text);
		box-shadow: var(--shadow-lg);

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
