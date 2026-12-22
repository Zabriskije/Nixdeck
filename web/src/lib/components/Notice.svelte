<!-- An icon saying something needs fixing, with what in its tooltip (names between backticks show
     as code). As large as the marks after a name. -->
<script lang="ts">
	import { NoticeIcon, WarnIcon } from '#lib/icons.ts';
	import type { CardNotice } from '#lib/reasons.ts';
	import Tooltip from './Tooltip.svelte';

	let {
		text,
		tone
	}: {
		text: string;
		/** As a title card's: file for what is wrong in a Nix file, warn for anything else. */
		tone: Exclude<CardNotice['tone'], 'info'>;
	} = $props();
</script>

<Tooltip {text}>
	<span class="notice" role="img" aria-label="Notice">
		{#if tone === 'file'}<NoticeIcon />{:else}<WarnIcon />{/if}
	</span>
</Tooltip>

<style>
	.notice {
		display: inline-flex;
		color: var(--color-warn);
		font-size: var(--mark-icon);
	}
</style>
