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
	{#if session.setup}<Setup />{:else}<Login />{/if}
{/if}

<style>
	.container {
		max-width: var(--container);
		margin: 0 auto;
		padding: 0 var(--space-4);
	}
</style>
