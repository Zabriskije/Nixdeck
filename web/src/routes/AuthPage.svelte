<script lang="ts">
	import type { Snippet } from 'svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import { meta } from '#lib/meta.ts';

	type Props = {
		/** The page's title, before the app's name. */
		title: string;
		/** The line under the app's name. */
		lead?: string;
		onsubmit: (e: SubmitEvent) => void;
		/** The form's fields and button: each field and its `.field-error` in a `.field`. */
		children: Snippet;
	};
	let { title, lead, onsubmit, children }: Props = $props();
</script>

<svelte:head><title>{title} · {meta.name}</title></svelte:head>

<div class="theme"><ThemeButton /></div>

<main>
	<div class="box stack">
		<header>
			<h1 class="wordmark">{meta.name}</h1>
			{#if lead}<p>{lead}</p>{/if}
		</header>
		<!-- The fields say what is wrong themselves, not the browser. -->
		<form class="form" novalidate {onsubmit}>
			{@render children()}
		</form>
	</div>
</main>

<style>
	.theme {
		position: absolute;
		top: var(--space-3);
		right: var(--space-3);
	}

	main {
		display: grid;
		align-items: center;
		min-height: 100svh;
		padding: var(--space-12) 0;
	}

	.box {
		gap: var(--space-5);
		width: 100%;
		max-width: var(--form-width);
		margin: 0 auto;
		padding: 0 var(--space-4);
	}

	header {
		display: grid;
		gap: var(--space-3);
		text-align: center;
	}

	h1 {
		margin: 0;
		font-size: var(--text-2xl);
		line-height: var(--leading-2xl);
	}

	header p {
		color: var(--color-muted);
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
	}

	form :global(.icon) {
		font-size: var(--icon-size);
	}
</style>
