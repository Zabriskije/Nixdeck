<script lang="ts">
	import '../app.css';
	import { untrack, type Snippet } from 'svelte';
	import Toasts from '#lib/components/Toasts.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import { updateToasts } from '#lib/updates.ts';
	import Login from './Login.svelte';
	import Navbar from './Navbar.svelte';
	import ProxyLogin from './ProxyLogin.svelte';
	import Setup from './Setup.svelte';

	let { children }: { children: Snippet } = $props();

	session.check();

	// Untracked: holding reads the toasts it changes.
	$effect(() => {
		const list = updateToasts(live.updates);
		untrack(() => toasts.hold('updates', list));
	});
</script>

{#if session.signedIn}
	<div class="container">
		<Navbar />
		{@render children()}
	</div>
	<Toasts />
{:else if session.signedIn === false}
	{#if session.auth === 'proxy'}<ProxyLogin />{:else if session.setup}<Setup />{:else}<Login />{/if}
{/if}

<style>
	/* The bar, then the page. */
	.container {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-4);
		max-width: var(--width-page);
		margin: 0 auto;
		padding: var(--space-4);
	}
</style>
