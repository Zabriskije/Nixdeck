<!-- A setting: its name, the control, and why it could not be saved. -->
<script lang="ts">
	import { because } from '#lib/errors.ts';
	import type { Snippet } from 'svelte';
	import CodeText from '#lib/components/CodeText.svelte';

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
	{#if error}<p class="error-text"><CodeText text={because('Could not save it', error)} /></p>{/if}
</div>

<style>
	.setting {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		max-width: var(--form-width);
	}

	.line {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);

		&.before,
		&.after {
			flex-direction: row;
			align-items: center;
			gap: var(--space-3);
		}
	}

	label {
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		font-weight: 500;
	}
</style>
