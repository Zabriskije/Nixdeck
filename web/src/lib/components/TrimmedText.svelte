<!-- Words trimmed to their letters, after their icon when there is one: what sits beside them
     centers on the letters, and their box ends where the letters do. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { icon, text }: { icon?: Snippet; text: string } = $props();
</script>

{#if icon}{@render icon()}{/if}<span class="trim-text">{text}</span>
