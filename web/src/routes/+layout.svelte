<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import { session } from '#lib/session.svelte.ts';
	import Login from './Login.svelte';
	import Navbar from './Navbar.svelte';

	let { children }: { children: Snippet } = $props();

	session.check();
</script>

{#if session.signedIn}
	<div class="container">
		<Navbar />
		{@render children()}
	</div>
{:else if session.signedIn === false}
	<Login />
{/if}

<style>
	.container {
		max-width: var(--container);
		margin: 0 auto;
		padding: 0 1rem;
	}
</style>
