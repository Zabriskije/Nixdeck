<!-- After a file's or a container's name, its state when it is not the usual one: Manual or
     Disabled, as an icon named in its tooltip. Autostart shows nothing. -->
<script lang="ts">
	import type { FileState } from '#lib/api.ts';
	import { DisabledIcon, ManualIcon } from '#lib/icons.ts';
	import Tooltip from './Tooltip.svelte';

	let { state }: { state?: FileState } = $props();

	const marks = {
		manual: { icon: ManualIcon, label: 'Manual' },
		disabled: { icon: DisabledIcon, label: 'Disabled' }
	};
	const mark = $derived(state && state !== 'autostart' ? marks[state] : undefined);
</script>

{#if mark}
	<Tooltip text={mark.label}>
		<span class="state-mark" role="img" aria-label={mark.label}><mark.icon /></span>
	</Tooltip>
{/if}

<style>
	.state-mark {
		display: inline-flex;
		flex-shrink: 0;
		color: var(--color-muted);
		font-size: var(--mark-icon);
	}
</style>
