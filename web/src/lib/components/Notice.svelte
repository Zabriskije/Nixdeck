<!-- An icon saying something needs fixing, with what in its tooltip (names between backticks show
     as code). As large as the marks after a name. -->
<script lang="ts">
	import { NoticeIcon } from '#lib/icons.ts';
	import Tooltip from './Tooltip.svelte';

	let { text }: { text: string } = $props();
</script>

<Tooltip {text}>
	<span class="notice" role="img" aria-label="Notice"><NoticeIcon /></span>
</Tooltip>

<style>
	.notice {
		display: inline-flex;
		color: var(--color-warn);
		font-size: var(--mark-icon);
	}
</style>
