<!-- Asks before leaving the page with changes not saved. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';

	let { url = $bindable(), onleave }: { url: URL | null; onleave: () => void } = $props();

	let dialog = $state<HTMLDialogElement>();
	$effect(() => {
		if (url) dialog?.showModal();
		else dialog?.close();
	});
</script>

<dialog bind:this={dialog} onclose={() => (url = null)} aria-labelledby="leave-title">
	<h2 id="leave-title">Leave without saving?</h2>
	<p>Your changes will be lost.</p>
	<div class="buttons">
		<Button variant="outline" onclick={() => (url = null)}>Stay</Button>
		<Button variant="primary" onclick={onleave}>Leave</Button>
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
		box-shadow:
			0 10px 15px -3px oklch(0% 0 0 / 0.1),
			0 4px 6px -4px oklch(0% 0 0 / 0.1);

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
