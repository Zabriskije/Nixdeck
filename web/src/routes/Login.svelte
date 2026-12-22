<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import Input from '#lib/components/Input.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import { LockIcon, SignInIcon } from '#lib/icons.ts';
	import { session } from '#lib/session.svelte.ts';
	import AuthPage from './AuthPage.svelte';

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

<AuthPage title="Sign in" {onsubmit}>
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
		{#if error}<p class="field-error"><CodeText text={error} /></p>{/if}
	</div>
	<Button variant="primary" type="submit" disabled={busy || password === ''} label="Sign in">
		{#if busy}<Spinner />{:else}<SignInIcon />{/if}
	</Button>
</AuthPage>
