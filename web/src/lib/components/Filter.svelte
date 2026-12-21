<!-- A field that narrows a list as you type. ⌘K / Ctrl+K anywhere, or / outside a field, goes to
     it: one per page. -->
<script lang="ts">
	import { ClearIcon } from '#lib/icons.ts';
	import Input from './Input.svelte';

	let {
		value = $bindable(''),
		placeholder = 'Filter...',
		class: className = ''
	}: { value?: string; placeholder?: string; class?: string } = $props();

	let field = $state<HTMLInputElement>();
	let focused = $state(false);

	const isMac = navigator.platform.toUpperCase().includes('MAC');

	function editing(target: EventTarget | null) {
		return (
			target instanceof HTMLElement &&
			(target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
		);
	}

	function onkeydown(e: KeyboardEvent) {
		const k = e.key.toLowerCase() === 'k' && (isMac ? e.metaKey : e.ctrlKey);
		const slash = e.key === '/' && !e.metaKey && !e.ctrlKey && !e.altKey && !editing(e.target);
		if (k || slash) {
			e.preventDefault();
			field?.focus();
		}
	}
</script>

<svelte:window {onkeydown} />

<Input
	class="filter {className}"
	{placeholder}
	autocomplete="off"
	aria-keyshortcuts={isMac ? 'Meta+K /' : 'Control+K /'}
	bind:value
	bind:ref={field}
	onfocus={() => (focused = true)}
	onblur={() => (focused = false)}
	end={value ? clear : focused ? undefined : keys}
/>

{#snippet clear()}
	<button class="clear" aria-label="Clear" onclick={() => (value = '')}><ClearIcon /></button>
{/snippet}
{#snippet keys()}
	<span class="keys" aria-hidden="true"><kbd>{isMac ? '⌘' : 'Ctrl'}</kbd><kbd>K</kbd></span>
{/snippet}

<style>
	/* As far in from the field's edge as the clear button's icon. */
	.keys {
		display: flex;
		gap: var(--space-1);
		padding-inline-end: var(--space-2);
		pointer-events: none;
	}

	kbd {
		display: inline-flex;
		align-items: center;
		height: var(--space-5);
		padding: 0 var(--space-1-5);
		border: 1px solid var(--color-border);
		border-radius: var(--radius-sm);
		background: var(--color-muted-bg);
		color: var(--color-muted);
		font-family: var(--font-mono);
		font-size: var(--text-2xs);
		line-height: 1;
		font-weight: 500;
	}

	.clear {
		display: grid;
		place-items: center;
		width: var(--space-7);
		height: var(--space-7);
		border: 0;
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--color-muted);
		font-size: var(--icon-size);

		&:active {
			background: color-mix(in srgb, var(--color-accent) 70%, transparent);
		}
		@media (hover: hover) {
			&:hover {
				background: color-mix(in srgb, var(--color-accent) 70%, transparent);
			}
		}
	}
</style>
