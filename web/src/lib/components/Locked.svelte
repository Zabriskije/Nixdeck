<!-- Says that something is set in the NixOS configuration, after a lock: names between backticks show
     as code. -->
<script lang="ts">
	import { LockIcon } from '#lib/icons.ts';
	import CodeText from './CodeText.svelte';
	import Tooltip from './Tooltip.svelte';

	let {
		text,
		more,
		trimmed = false
	}: {
		text: string;
		/** In its tooltip. */
		more?: string;
		/** As tall as its letters, for beside a title. */
		trimmed?: boolean;
	} = $props();
</script>

<Tooltip text={more}>
	<span class={['locked description', { trimmed }]}>
		<span class="mark"><LockIcon /></span>
		<span class={{ 'trim-text': trimmed }}><CodeText {text} /></span>
	</span>
</Tooltip>

<style>
	.locked {
		display: inline-flex;
		align-items: start;
		gap: var(--space-1-5);
	}

	/* As tall as a line, so it stays on the first when the text wraps. */
	.mark {
		display: inline-flex;
		align-items: center;
		height: var(--leading-sm);
		font-size: var(--mark-icon);
	}

	/* As tall as the first line's capitals, the icon past them on either side. */
	.trimmed .mark {
		height: 1cap;
	}
</style>
