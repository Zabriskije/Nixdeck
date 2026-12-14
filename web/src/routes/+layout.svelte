<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import { session } from '#lib/session.svelte.ts';
	import Login from './Login.svelte';
	import Navbar from './Navbar.svelte';
	import Setup from './Setup.svelte';

	let { children }: { children: Snippet } = $props();

	session.check();
</script>

{#if session.signedIn}
	<div class="container">
		<Navbar />
		{@render children()}
	</div>
{:else if session.signedIn === false}
	{#if session.setup}<Setup />{:else}<Login />{/if}
{/if}

<style>
	.container {
		max-width: var(--container);
		margin: 0 auto;
		padding: 0 1rem;

		/* A page that fits the window gets what the bar leaves of it. */
		&:has(> :global(.fit)) {
			display: flex;
			flex-direction: column;
			height: 100dvh;
		}
	}
</style>
