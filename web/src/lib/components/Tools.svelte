<!-- Controls kept together, as close as a field's buttons. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		children,
		reverse = false,
		class: className = ''
	}: {
		children: Snippet;
		/** When they part, the last goes on top. */
		reverse?: boolean;
		class?: string;
	} = $props();
</script>

<div class={['tools', className, { reverse }]}>{@render children()}</div>

<style>
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}

	.reverse {
		flex-wrap: wrap-reverse;
	}
</style>
