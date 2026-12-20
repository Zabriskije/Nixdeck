<!-- A setting: its name, the control, and why it could not be saved. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		label,
		control = 'below',
		error = null,
		children
	}: {
		label: string;
		/** Where the control is: below its name, or beside it, before (a switch) or after. */
		control?: 'below' | 'before' | 'after';
		/** What went wrong saving it. */
		error?: string | null;
		/** The control, given the id its name labels. */
		children: Snippet<[string]>;
	} = $props();

	const id = $props.id();
</script>

<div class="setting">
	<div class="line {control}">
		{#if control === 'before'}{@render children(`setting-${id}`)}{/if}
		<label for="setting-{id}">{label}</label>
		{#if control !== 'before'}{@render children(`setting-${id}`)}{/if}
	</div>
	{#if error}<p class="error">Could not save it: {error}.</p>{/if}
</div>

<style>
	.setting {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		max-width: 21.5em;
	}

	.line {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;

		&.before,
		&.after {
			flex-direction: row;
			align-items: center;
			gap: 0.75rem;
		}
	}

	label {
		font-size: 0.875rem;
		font-weight: 500;
	}

	.error {
		color: var(--color-crit);
		font-size: 0.875rem;
		line-height: 1.625;
	}
</style>
