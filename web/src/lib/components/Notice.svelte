<!-- An icon saying something needs fixing, with what in its tooltip (names between backticks show
     as code). Sized from the state's dot on its line. -->
<script lang="ts">
	import { NoticeIcon } from '#lib/icons.ts';
	import Tooltip from './Tooltip.svelte';

	let { text, size = '0.5rem' }: { text: string; size?: string } = $props();
</script>

<Tooltip {text}>
	<span class="notice" style:--size={size} role="img" aria-label="Notice"><NoticeIcon /></span>
</Tooltip>

<style>
	.notice {
		display: inline-flex;
		color: var(--color-warn);
		/* 0.875rem beside a 0.5rem dot. */
		font-size: calc(var(--size) * 1.75);
	}
</style>
