<!-- A file's state, when it is not the usual one: Manual or Disabled. Autostart shows nothing. -->
<script lang="ts">
	import type { FileState } from '#lib/api.ts';

	let { state }: { state?: FileState } = $props();

	const label = { autostart: 'Autostart', manual: 'Manual', disabled: 'Disabled' };
</script>

{#if state && state !== 'autostart'}
	<span class="pill pill-text state-pill">{label[state]}</span>
{/if}

<style>
	.state-pill {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		font-family: var(--font-sans);
	}
</style>
