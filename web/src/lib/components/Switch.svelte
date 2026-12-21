<!-- A yes or no: a checkbox drawn as a switch, so keyboards and screen readers know it as one. -->
<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';

	let {
		checked = $bindable(false),
		class: className = '',
		...rest
	}: Omit<HTMLInputAttributes, 'type' | 'role'> & { checked?: boolean } = $props();
</script>

<input type="checkbox" role="switch" class="switch {className}" bind:checked {...rest} />

<style>
	.switch {
		appearance: none;
		display: inline-flex;
		flex: none;
		align-items: center;
		width: var(--space-11);
		height: var(--space-6);
		margin: 0;
		padding: 0;
		border: 2px solid transparent;
		border-radius: var(--radius-full);
		background: var(--color-input);
		cursor: pointer;
		transition: background-color var(--duration-default);

		&::before {
			content: '';
			width: var(--space-5);
			height: var(--space-5);
			border-radius: 50%;
			background: var(--color-bg);
			box-shadow: var(--shadow-lg);
			transition: translate var(--duration-default);
		}
		&:checked {
			background: var(--color-primary);
			&::before {
				translate: 1.25rem;
			}
		}
		&:focus-visible {
			outline: 2px solid var(--color-ring);
			outline-offset: 2px;
		}
		&:disabled {
			cursor: default;
			opacity: 0.5;
		}
	}
</style>
