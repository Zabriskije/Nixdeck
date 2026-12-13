<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Input from '#lib/components/Input.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import ThemeButton from '#lib/components/ThemeButton.svelte';
	import { LockIcon, SignInIcon } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import { session } from '#lib/session.svelte.ts';

	let password = $state('');
	let error = $state<string | null>(null);
	let busy = $state(false);

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = await session.signIn(password);
		busy = false;
	}
</script>

<svelte:head><title>Sign in · {meta.name}</title></svelte:head>

<div class="theme"><ThemeButton /></div>

<main>
	<div class="box">
		<header>
			<h1>{meta.name}</h1>
			<p>Enter the password to sign in</p>
		</header>
		<form {onsubmit}>
			<div class="field">
				<label class="sr-only" for="password">Password</label>
				<Input
					id="password"
					type="password"
					icon={LockIcon}
					placeholder="Password"
					autocomplete="current-password"
					required
					autofocus
					invalid={!!error}
					bind:value={password}
					oninput={() => (error = null)}
				/>
				{#if error}<p class="error">{error}</p>{/if}
			</div>
			<Button variant="primary" type="submit" disabled={busy}>
				{#if busy}<Spinner />{:else}<SignInIcon />{/if}
				Sign in
			</Button>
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
	}

	.field {
		display: grid;
		gap: 0.25rem;
	}

	.error {
		margin: 0;
		padding: 0 0.25rem;
		color: var(--color-crit);
		font-size: 0.75rem;
	}

	form :global(.button) {
		gap: 0.5rem;
	}
</style>
