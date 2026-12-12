<script lang="ts">
	type Health = { name: string; status: string };

	const health: Promise<Health> = fetch('/api/health').then((response) => {
		if (!response.ok) throw new Error(`The server answered ${response.status}.`);
		return response.json();
	});
</script>

<main>
	{#await health}
		<p class="muted">Connecting…</p>
	{:then { name, status }}
		<h1>{name}</h1>
		<p class="ok">Server {status}</p>
	{:catch error}
		<h1>sysdeck</h1>
		<p class="fault">{error.message}</p>
	{/await}
</main>

<style>
	main {
		padding: 2rem;
	}

	.muted {
		color: var(--color-muted);
	}

	.ok {
		color: var(--color-success);
	}

	.fault {
		color: var(--color-danger);
	}
</style>
