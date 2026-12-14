<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import Input from '#lib/components/Input.svelte';
	import NewPassword, { newPasswordReady } from '#lib/components/NewPassword.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import { KeyIcon, SignInIcon } from '#lib/icons.ts';
	import { session } from '#lib/session.svelte.ts';
	import AuthPage from './AuthPage.svelte';

	let code = $state('');
	let password = $state('');
	let again = $state('');
	let error = $state<string | null>(null);
	let busy = $state(false);

	async function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = await session.setUp(code, password);
		busy = false;
	}
</script>

<AuthPage title="Set password" lead="Choose your password" {onsubmit}>
	<div class="field">
		<label class="sr-only" for="code">Code</label>
		<Input
			id="code"
			icon={KeyIcon}
			placeholder="Code"
			autocomplete="off"
			spellcheck={false}
			required
			autofocus
			invalid={!!error}
			bind:value={code}
			oninput={() => (error = null)}
		/>
		{#if error}
			<p class="field-error">{error}</p>
		{:else}
			<p class="hint">Find it with <code>journalctl -u sysdeck</code></p>
		{/if}
	</div>
	<NewPassword bind:value={password} bind:again />
	<Button
		variant="primary"
		type="submit"
		disabled={busy || code === '' || !newPasswordReady(password, again)}
		label="Set password"
	>
		{#if busy}<Spinner />{:else}<SignInIcon />{/if}
	</Button>
</AuthPage>

<style>
	.hint {
		margin: 0;
		padding: 0 0.25rem;
		color: var(--color-muted);
		font-size: 0.75rem;
	}
</style>
