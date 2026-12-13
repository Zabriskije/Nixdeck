<script lang="ts">
	import type { Snippet } from 'svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import { meta } from '#lib/meta.ts';

	type Props = {
		/** The page's title, before the app's name. */
		title: string;
		/** The line under the app's name. */
		lead: string;
		onsubmit: (e: SubmitEvent) => void;
		/** The form's fields and button: each field and its `.field-error` in a `.field`. */
		children: Snippet;
	};
	let { title, lead, onsubmit, children }: Props = $props();
</script>

<svelte:head><title>{title} · {meta.name}</title></svelte:head>

<div class="theme"><ThemeButton /></div>

<main>
	<div class="box">
		<header>
			<h1>{meta.name}</h1>
			<p>{lead}</p>
		</header>
		<!-- The fields say what is wrong themselves, not the browser. -->
		<form novalidate {onsubmit}>
			{@render children()}
		</form>
	</div>
</main>

<style>
	.theme {
		position: absolute;
		top: 0.75rem;
		right: 0.75rem;
	}

	main {
		display: grid;
		align-items: center;
		min-height: 100svh;
		padding: 3rem 0;
	}

	.box {
		display: grid;
		gap: 1.25rem;
		width: 100%;
		max-width: 21.5em;
		margin: 0 auto;
		padding: 0 1rem;
	}

	header {
		text-align: center;
	}

	h1 {
		margin: 0 0 0.75rem;
		font-size: 1.75rem;
		font-weight: 700;
		letter-spacing: -0.03em;
	}

	header p {
		margin: 0;
		color: var(--color-muted);
		font-size: 0.875rem;
	}

	form {
		display: grid;
		gap: 0.625rem;

		:global(.icon) {
			font-size: 1rem;
		}
		:global(.button) {
			gap: 0.5rem;
		}
	}
</style>
