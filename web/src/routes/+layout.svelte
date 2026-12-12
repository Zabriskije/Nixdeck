<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import Navbar from './Navbar.svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="container">
	<Navbar />
	{@render children()}
</div>

<style>
	.container {
		max-width: var(--container);
		margin: 0 auto;
		padding: 0 1rem;
	}
</style>
